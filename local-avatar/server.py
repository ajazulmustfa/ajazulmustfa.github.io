"""Optional ID7M local MuseTalk 1.5 clip renderer. Run on the user's Windows GPU PC."""
import argparse
import hmac
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

HOST = "127.0.0.1"
PORT = 8766
ORIGINS = frozenset((
    "https://ajazul.is-a.dev",
    "https://ajazulmustfa.github.io",
    "http://127.0.0.1:8765",
))
MAX_REQUEST = 16000
MAX_TEXT = 1200
MAX_VIDEO = 32 * 1024 * 1024
RENDER_TIMEOUT = 600
HERE = Path(__file__).resolve().parent

class RenderError(Exception):
    pass

def validate_request(data):
    if not isinstance(data, dict) or set(data) != {"text", "language"}:
        raise ValueError("Expected text and language.")
    text = data["text"]
    if not isinstance(text, str) or not text.strip() or len(text) > MAX_TEXT:
        raise ValueError("Text must contain 1–1200 characters.")
    if data["language"] not in ("hi-IN", "en-IN"):
        raise ValueError("Choose Hindi or English (India).")
    return text.strip(), data["language"]

def run_command(args, cwd, timeout):
    # Do not use a shell or log the request contents.
    try:
        subprocess.run(args, cwd=cwd, check=True, timeout=timeout,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except (OSError, subprocess.SubprocessError) as error:
        raise RenderError("Local render step failed or timed out. Check GPU, models, voices and FFmpeg.") from error

class MuseRenderer:
    def __init__(self, root, portrait, python, ffmpeg, powershell):
        self.root = Path(root).resolve()
        self.portrait = Path(portrait).resolve()
        self.python = python
        self.ffmpeg = ffmpeg
        self.powershell = powershell

    def check(self):
        required = (
            self.root / "scripts/inference.py",
            self.root / "models/musetalkV15/unet.pth",
            self.root / "models/musetalkV15/musetalk.json",
            self.root / "models/sd-vae/diffusion_pytorch_model.bin",
            self.root / "models/whisper/pytorch_model.bin",
            self.root / "models/dwpose/dw-ll_ucoco_384.pth",
            self.root / "models/face-parse-bisent/79999_iter.pth",
            self.root / "models/face-parse-bisent/resnet18-5c106cde.pth",
            self.portrait,
        )
        for path in required:
            if not path.is_file():
                raise RenderError("Missing prerequisite: " + str(path))
        if not self.ffmpeg or not self.powershell:
            raise RenderError("FFmpeg and Windows PowerShell (System.Speech) are required.")
        # MuseTalk itself uses unquoted paths in its FFmpeg command assembly.
        if any(char.isspace() or char in '&|<>^;%' for char in str(self.root)):
            raise RenderError("Use a MuseTalk directory without spaces or shell-special characters, e.g. C:/MuseTalk.")
        try:
            gpu = subprocess.run([self.python, "-c",
                "import torch; assert torch.cuda.is_available(), 'CUDA GPU unavailable'; "
                "p=torch.cuda.get_device_properties(0); print(p.name, round(p.total_memory/1024**3,1), 'GiB VRAM')"],
                cwd=self.root, check=True, timeout=60, capture_output=True, text=True)
        except (OSError, subprocess.SubprocessError) as error:
            raise RenderError("CUDA unavailable in the selected MuseTalk Python environment.") from error
        return gpu.stdout.strip()

    def render(self, text, language):
        # Isolated, short relative paths avoid upstream FFmpeg shell quoting issues.
        with tempfile.TemporaryDirectory(prefix="id7m_", dir=self.root) as tmp:
            work = Path(tmp)
            relative = work.relative_to(self.root)
            portrait = work / "portrait.png"
            audio = work / "speech.wav"
            request = work / "speech.json"
            cfg = work / "job.yaml"
            output = work / "results" / "v15" / "id7m.mp4"
            request.write_text(json.dumps({"text": text, "language": language}, ensure_ascii=False), encoding="utf-8")
            run_command([self.ffmpeg, "-y", "-i", str(self.portrait), "-frames:v", "1", str(portrait)], self.root, 30)
            run_command([self.powershell, "-NoProfile", "-NonInteractive", "-File", str(HERE / "speak.ps1"),
                         "-InputPath", str(request), "-OutputPath", str(audio)], self.root, 90)
            # JSON quoting is valid YAML; no data from the user enters CLI flags or file names.
            cfg.write_text(json.dumps({"id7m": {"video_path": (relative / "portrait.png").as_posix(),
                "audio_path": (relative / "speech.wav").as_posix(), "result_name": "id7m.mp4"}}), encoding="utf-8")
            run_command([self.python, "-m", "scripts.inference", "--inference_config", (relative / "job.yaml").as_posix(),
                "--result_dir", (relative / "results").as_posix(), "--unet_model_path", "models/musetalkV15/unet.pth",
                "--unet_config", "models/musetalkV15/musetalk.json", "--version", "v15", "--fps", "25",
                "--batch_size", "2", "--use_float16", "--ffmpeg_path", str(Path(self.ffmpeg).parent)],
                self.root, RENDER_TIMEOUT)
            if not output.is_file() or not 0 < output.stat().st_size <= MAX_VIDEO:
                raise RenderError("MuseTalk did not produce a usable video within the size limit.")
            return output.read_bytes()

class LocalServer(ThreadingHTTPServer):
    daemon_threads = True
    def __init__(self, address, renderer, token):
        super().__init__(address, Handler)
        self.renderer = renderer
        self.token = token
        self.render_lock = threading.Lock()

class Handler(BaseHTTPRequestHandler):
    server_version = "ID7M-LocalAvatar/1"
    def setup(self):
        super().setup()
        self.connection.settimeout(20)

    def allowed_origin(self):
        return self.headers.get("Origin") in ORIGINS and self.headers.get("Host") == f"{HOST}:{self.server.server_port}"

    def authorized(self):
        supplied = self.headers.get("Authorization", "")
        return hmac.compare_digest(supplied.encode("utf-8"), ("Bearer " + self.server.token).encode("utf-8"))

    def headers_for(self, content_type, length):
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(length))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Vary", "Origin")
        if self.allowed_origin():
            self.send_header("Access-Control-Allow-Origin", self.headers["Origin"])
        self.end_headers()

    def respond(self, status, body, content_type="application/json"):
        if not isinstance(body, bytes):
            body = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.headers_for(content_type, len(body))
        try:
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError, TimeoutError):
            pass

    def do_OPTIONS(self):
        if not self.allowed_origin() or self.path != "/render":
            self.respond(403, {"error":"Origin not allowed."})
            return
        self.send_response(204)
        self.send_header("Access-Control-Allow-Methods", "POST, OPTIONS")
        self.send_header("Access-Control-Allow-Headers", "Authorization, Content-Type")
        if self.headers.get("Access-Control-Request-Private-Network") == "true":
            self.send_header("Access-Control-Allow-Private-Network", "true")
        self.headers_for("text/plain", 0)

    def do_POST(self):
        if not self.allowed_origin() or not self.authorized():
            self.respond(403, {"error":"Local renderer authorization required."})
            return
        if self.path != "/render":
            self.respond(404, {"error":"Not found."})
            return
        if self.headers.get_content_type() != "application/json":
            self.respond(415, {"error":"JSON required."})
            return
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= MAX_REQUEST:
                self.respond(413, {"error":"Request too large or empty."})
                return
            text, language = validate_request(json.loads(self.rfile.read(length)))
        except (ValueError, TypeError, UnicodeError, TimeoutError):
            self.respond(400, {"error":"Invalid render request (1–1200 characters)."})
            return
        if not self.server.render_lock.acquire(blocking=False):
            self.respond(409, {"error":"A local render is already running; please wait."})
            return
        try:
            video = self.server.renderer.render(text, language)
            self.respond(200, video, "video/mp4")
        except RenderError as error:
            self.respond(503, {"error":str(error)})
        except Exception:
            self.respond(500, {"error":"Unexpected local render failure."})
        finally:
            self.server.render_lock.release()

    def log_message(self, format, *args):
        # Do not persist request bodies, auth headers or user text.
        pass

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--musetalk-dir", required=True)
    parser.add_argument("--portrait", default=str(HERE.parent / "frontend/assets/id7m-avatar.webp"))
    parser.add_argument("--python", default=sys.executable)
    parser.add_argument("--check", action="store_true", help="Check model files, FFmpeg and CUDA without serving.")
    args = parser.parse_args()
    renderer = MuseRenderer(args.musetalk_dir, args.portrait, args.python,
                            shutil.which("ffmpeg"), shutil.which("powershell.exe"))
    try:
        print("GPU:", renderer.check())
    except RenderError as error:
        parser.exit(1, str(error) + "\n")
    if args.check:
        return
    token = secrets.token_urlsafe(32)
    with LocalServer((HOST, PORT), renderer, token) as server:
        print(f"Listening only at http://{HOST}:{PORT}", flush=True)
        print("Paste this temporary token into ID7M's local avatar controls:", token, flush=True)
        print("Ctrl+C to stop. Do not share the token.", flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass

if __name__ == "__main__":
    main()
