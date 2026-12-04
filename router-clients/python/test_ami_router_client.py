import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from ami_router_client import Client, Pending, RouterError

# path -> (status, content type, body), the way the real router answers.
REPLIES = {
    "/v1/search": (200, "application/json", '{"provider":"serper","results":[{"title":"Go","url":"https://go.dev"}]}'),
    "/v1/research": (202, "application/json", '{"provider":"exa","pending":true,"id":"job1"}'),
    "/v1/scrape": (502, "application/json", '{"attempts":[{"provider":"firecrawl","error":"down"}],"error":"down"}'),
    "/v1/answer": (
        200,
        "text/event-stream",
        'data: {"provider":"exa","text":"Go was "}\n\n'
        'data: {"provider":"exa","text":"made at Google"}\n\n'
        'event: done\ndata: {"provider":"exa","error":"exa: connection reset"}\n\n',
    ),
    # Other cases, reached with a base_url that adds the prefix.
    "/ok/v1/answer": (200, "text/event-stream", 'data: {"text":"Go"}\n\nevent: done\ndata: {"provider":"exa"}'),
    "/cut/v1/answer": (200, "text/event-stream", 'data: {"text":"Go was "}\n\n'),
    "/null/v1/search": (502, "application/json", "null"),
    "/html/v1/search": (200, "text/html", "<html>proxy login</html>"),
    # One chunk's JSON split over two data lines, as the SSE spec allows.
    "/multi/v1/answer": (
        200,
        "text/event-stream",
        'data: {"provider":"exa",\ndata: "text":"Go"}\n\nevent: done\ndata: {"provider":"exa"}\n\n',
    ),
    "/empty/v1/search": (200, "application/json", ""),
}


class FakeRouter(BaseHTTPRequestHandler):
    last = None

    def do_POST(self):
        FakeRouter.last = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.headers["Authorization"] != "Bearer k":
            return self.reply(401, "application/json", '{"error":"invalid API key"}')
        self.reply(*REPLIES[self.path])

    def reply(self, status, ctype, body):
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.end_headers()
        self.wfile.write(body.encode())

    def log_message(self, *args):
        pass


class ClientTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), FakeRouter)
        threading.Thread(target=cls.server.serve_forever, daemon=True).start()
        cls.url = f"http://127.0.0.1:{cls.server.server_port}"

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def test_search(self):
        res = Client("k", self.url).search("go", 3, provider="serper")
        self.assertEqual(res["results"][0]["url"], "https://go.dev")
        self.assertEqual(FakeRouter.last, {"query": "go", "limit": 3, "provider": "serper", "raw": False})

    def test_pending(self):
        with self.assertRaises(Pending) as ctx:
            Client("k", self.url).research("go")
        self.assertEqual((ctx.exception.id, ctx.exception.provider), ("job1", "exa"))

    def test_every_provider_failed(self):
        with self.assertRaises(RouterError) as ctx:
            Client("k", self.url).scrape("https://go.dev")
        self.assertEqual(ctx.exception.status, 502)
        self.assertEqual(ctx.exception.body["attempts"][0]["provider"], "firecrawl")

    def test_wrong_key(self):
        with self.assertRaises(RouterError) as ctx:
            Client("nope", self.url).search("go")
        self.assertEqual(ctx.exception.status, 401)

    def test_stream_fails_partway(self):
        text = ""
        with self.assertRaises(RouterError) as ctx:
            for chunk in Client("k", self.url).answer_stream("go"):
                text += chunk["text"]
        self.assertEqual(text, "Go was made at Google")
        self.assertEqual(str(ctx.exception), "ami router: exa: connection reset")
        self.assertTrue(FakeRouter.last["stream"])

    def test_stream_ends_cleanly(self):
        chunks = [c["text"] for c in Client("k", self.url + "/ok/").answer_stream("go")]
        self.assertEqual(chunks, ["Go"])

    def test_stream_cut_off(self):
        with self.assertRaisesRegex(RouterError, "stream ended before the done event"):
            list(Client("k", self.url + "/cut").answer_stream("go"))

    def test_error_replies_that_arent_objects(self):
        for prefix, status in (("/null", 502), ("/html", 200)):
            with self.assertRaises(RouterError) as ctx:
                Client("k", self.url + prefix).search("go")
            self.assertEqual(ctx.exception.status, status)

    def test_data_split_over_lines(self):
        chunks = [c["text"] for c in Client("k", self.url + "/multi").answer_stream("go")]
        self.assertEqual(chunks, ["Go"])

    def test_empty_reply(self):
        with self.assertRaisesRegex(RouterError, "empty reply"):
            Client("k", self.url + "/empty").search("go")


if __name__ == "__main__":
    unittest.main()
