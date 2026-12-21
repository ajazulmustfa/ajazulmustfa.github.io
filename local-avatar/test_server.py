import http.client
import json
import threading
import unittest
from server import LocalServer, validate_request

class FakeRenderer:
    def __init__(self):
        self.requests = []
    def render(self, text, language):
        self.requests.append((text,language))
        return b"mock mp4 content"

class ServerTests(unittest.TestCase):
    def setUp(self):
        self.renderer = FakeRenderer()
        self.server = LocalServer(("127.0.0.1",0),self.renderer,"secret")
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()
    def request(self, method="POST", origin="https://ajazul.is-a.dev", token="secret", body=None, path="/render", extra=None):
        connection = http.client.HTTPConnection("127.0.0.1",self.server.server_port,timeout=5)
        headers = {"Origin":origin,"Authorization":"Bearer "+token,"Content-Type":"application/json"}
        if extra: headers.update(extra)
        try:
            connection.request(method,path,body=json.dumps(body if body is not None else {"text":"Hello","language":"en-IN"}),headers=headers)
            response=connection.getresponse()
            return response.status,dict(response.getheaders()),response.read()
        finally:
            connection.close()

    def test_render_and_cors(self):
        code,headers,body=self.request()
        self.assertEqual(code,200)
        self.assertEqual(headers["Content-Type"],"video/mp4")
        self.assertEqual(headers["Cache-Control"],"no-store")
        self.assertEqual(headers["Access-Control-Allow-Origin"],"https://ajazul.is-a.dev")
        self.assertEqual(body,b"mock mp4 content")
        self.assertEqual(self.renderer.requests,[("Hello","en-IN")])

    def test_security(self):
        for options in ({"token":"bad"},{"origin":"https://evil.example"},{"extra":{"Host":"evil.example"}}):
            code,headers,_=self.request(**options)
            self.assertEqual(code,403)
            if "origin" in options or "extra" in options: self.assertNotIn("Access-Control-Allow-Origin",headers)
        self.assertEqual(self.renderer.requests,[])

    def test_preflight(self):
        code,headers,_=self.request(method="OPTIONS",extra={"Access-Control-Request-Private-Network":"true"})
        self.assertEqual(code,204)
        self.assertEqual(headers["Access-Control-Allow-Private-Network"],"true")
        self.assertEqual(self.request(method="OPTIONS",origin="https://evil.example")[0],403)

    def test_validation_and_busy(self):
        for body in ({"text":"", "language":"hi-IN"},{"text":"x"*1201,"language":"en-IN"},{"text":"test","language":"xx"}):
            self.assertEqual(self.request(body=body)[0],400)
        self.assertEqual(self.request(extra={"Content-Type":"text/plain"})[0],415)
        self.assertEqual(self.request(path="/other")[0],404)
        with self.server.render_lock:
            self.assertEqual(self.request()[0],409)
        self.assertEqual(self.renderer.requests,[])

    def test_validate_hindi(self):
        self.assertEqual(validate_request({"text":" नमस्ते ", "language":"hi-IN"}),("नमस्ते","hi-IN"))

if __name__=="__main__":
    unittest.main()
