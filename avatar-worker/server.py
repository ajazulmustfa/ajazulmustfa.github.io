"""Optional private Linux GPU worker for ID7M. Disabled unless started explicitly."""
import argparse
import hmac
import json
import os
from pathlib import Path
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MAX_VIDEO = 24 * 1024 * 1024

def validate(data):
    if not isinstance(data, dict) or set(data) != {"text", "language"}:
        raise ValueError("Invalid request")
    text, language = data["text"], data["language"]
    if not isinstance(text, str) or not 1 <= len(text.strip()) <= 1200 or language not in ("hi-IN", "en-IN"):
        raise ValueError("Invalid request")
    return text.strip(), language

def run(args, cwd, timeout, text=None):
    subprocess.run(args, cwd=cwd, input=text, text=True, timeout=timeout,
                   check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

class Renderer:
    def __init__(self, args):
        self.args = args
        self.root = Path(args.musetalk_dir).resolve()
        self.source = Path(args.portrait).resolve()
        self.models = {"hi-IN": Path(args.hindi_model).resolve(), "en-IN": Path(args.english_model).resolve()}
        if not self.source.is_file() or not all(path.is_file() for path in self.models.values()):
            raise ValueError("Portrait or Piper model missing")
        if any(c.isspace() or c in '&|<>^;%$' for c in str(self.root)):
            raise ValueError("Use a simple MuseTalk path without shell characters")
    def render(self, text, language):
        with tempfile.TemporaryDirectory(prefix="id7m_", dir=self.root) as directory:
            work = Path(directory)
            relative = work.relative_to(self.root)
            reference, wav, cfg = work/"portrait.mp4", work/"speech.wav", work/"job.json"
            # Local TTS, no cloud speech or cloned voice. Text goes only to Piper stdin.
            run([self.args.piper, "--model", str(self.models[language]), "--output_file", str(wav)], self.root, 25, text)
            if self.source.suffix.lower() in (".webm", ".mp4"):
                run([self.args.ffmpeg, "-y", "-i", str(self.source), "-an", "-r", "25", "-pix_fmt", "yuv420p", str(reference)], self.root, 15)
            else:
                reference = work/"portrait.png"
                run([self.args.ffmpeg, "-y", "-i", str(self.source), "-frames:v", "1", str(reference)], self.root, 15)
            cfg.write_text(json.dumps({"id7m":{"video_path":(relative/reference.name).as_posix(),
                "audio_path":(relative/"speech.wav").as_posix(), "result_name":"id7m.mp4"}}), encoding="utf-8")
            run([self.args.python,"-m","scripts.inference","--inference_config",(relative/"job.json").as_posix(),
                "--result_dir",(relative/"results").as_posix(),"--unet_model_path","models/musetalkV15/unet.pth",
                "--unet_config","models/musetalkV15/musetalk.json","--version","v15","--fps","25","--batch_size","2","--use_float16",
                "--ffmpeg_path",str(Path(self.args.ffmpeg).resolve().parent)],self.root,115)
            output=work/"results"/"v15"/"id7m.mp4"
            if not output.is_file() or not 12 <= output.stat().st_size <= MAX_VIDEO:
                raise ValueError("No bounded MP4 output")
            return output.read_bytes()

class Worker(ThreadingHTTPServer):
    daemon_threads = True
    def __init__(self, address, renderer, secret):
        super().__init__(address, Handler)
        self.renderer, self.secret = renderer, secret
        self.lock = threading.Lock()

class Handler(BaseHTTPRequestHandler):
    def setup(self):
        super().setup()
        self.connection.settimeout(15)
    def respond(self, code, data, kind="application/json"):
        self.send_response(code)
        self.send_header("Content-Type",kind)
        self.send_header("Content-Length",str(len(data)))
        self.send_header("Cache-Control","no-store")
        self.send_header("X-Content-Type-Options","nosniff")
        self.end_headers()
        try: self.wfile.write(data)
        except (BrokenPipeError, ConnectionResetError, TimeoutError): pass
    def do_POST(self):
        if not hmac.compare_digest(self.headers.get("Authorization","").encode("utf-8"),("Bearer "+self.server.secret).encode("utf-8")):
            self.respond(403,b'{"error":"Forbidden"}');return
        if self.path!="/render":
            self.respond(404,b'{"error":"Not found"}');return
        try:
            length=int(self.headers.get("Content-Length","0"))
            if not 0<length<=12000 or self.headers.get_content_type()!="application/json": raise ValueError()
            text, language=validate(json.loads(self.rfile.read(length)))
        except (ValueError, TypeError, TimeoutError):
            self.respond(400,b'{"error":"Invalid input"}');return
        if not self.server.lock.acquire(blocking=False):
            self.respond(409,b'{"error":"Busy"}');return
        try:
            video=self.server.renderer.render(text,language)
            self.respond(200,video,"video/mp4")
        except (OSError, ValueError, subprocess.SubprocessError):
            self.respond(503,b'{"error":"Render failed"}')
        finally: self.server.lock.release()
    def log_message(self, *args):
        pass

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--musetalk-dir",required=True)
    parser.add_argument("--portrait",default=str(Path(__file__).resolve().parent.parent/"frontend/assets/id7m-idle.webm"))
    parser.add_argument("--hindi-model",required=True)
    parser.add_argument("--english-model",required=True)
    parser.add_argument("--python",required=True)
    parser.add_argument("--piper",required=True)
    parser.add_argument("--ffmpeg",default="/usr/bin/ffmpeg")
    args=parser.parse_args()
    secret=os.environ.get("ID7M_AVATAR_RENDER_SECRET","")
    if len(secret)<32: parser.error("Set a private 32+ character worker secret")
    renderer=Renderer(args)
    run([args.python,"-c","import torch; assert torch.cuda.is_available()"],renderer.root,30)
    # Only loopback. Operators must configure private TLS ingress separately.
    with Worker(("127.0.0.1",8766),renderer,secret) as server:
        server.serve_forever()

if __name__=="__main__":
    main()
