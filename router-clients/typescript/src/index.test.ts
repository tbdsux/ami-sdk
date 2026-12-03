import assert from "node:assert/strict";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { after, before, test } from "node:test";
import { Client, PendingError, RouterError } from "./index.ts";

// path -> [status, content type, body], the way the real router answers.
const replies: Record<string, [number, string, string]> = {
  "/v1/search": [200, "application/json", '{"provider":"serper","results":[{"title":"Go","url":"https://go.dev"}]}'],
  "/v1/research": [202, "application/json", '{"provider":"exa","pending":true,"id":"job1"}'],
  "/v1/scrape": [502, "application/json", '{"attempts":[{"provider":"firecrawl","error":"down"}],"error":"down"}'],
  "/v1/answer": [
    200,
    "text/event-stream",
    'data: {"provider":"exa","text":"Go was "}\n\n' +
      'data: {"provider":"exa","text":"made at Google"}\n\n' +
      'event: done\ndata: {"provider":"exa","error":"exa: connection reset"}\n\n',
  ],
};

let server: Server;
let router: Client;
let last: Record<string, unknown>; // the last request body

before(async () => {
  server = createServer(async (req, res) => {
    let body = "";
    for await (const part of req) body += part;
    last = JSON.parse(body);
    const ok = req.headers.authorization === "Bearer k";
    const [status, type, reply] = ok ? replies[req.url ?? ""] : [401, "application/json", '{"error":"invalid API key"}'];
    res.writeHead(status, { "Content-Type": type }).end(reply);
  });
  await new Promise<void>((ok) => server.listen(0, "127.0.0.1", ok));
  router = new Client({ apiKey: "k", baseURL: `http://127.0.0.1:${(server.address() as AddressInfo).port}` });
});

after(() => server.close());

test("search", async () => {
  const res = await router.search("go", { limit: 3, provider: "serper" });
  assert.equal(res.results?.[0]?.url, "https://go.dev");
  assert.deepEqual(last, { query: "go", limit: 3, provider: "serper" });
});

test("pending job", async () => {
  await assert.rejects(router.research("go"), (e) => e instanceof PendingError && e.id === "job1" && e.provider === "exa");
});

test("every provider failed", async () => {
  await assert.rejects(
    router.scrape("https://go.dev"),
    (e) => e instanceof RouterError && e.status === 502 && e.body.attempts?.length === 1,
  );
});

test("wrong key", async () => {
  const bad = new Client({ apiKey: "nope", baseURL: router.baseURL });
  await assert.rejects(bad.search("go"), (e) => e instanceof RouterError && e.status === 401);
});

test("stream fails partway", async () => {
  let text = "";
  await assert.rejects(async () => {
    for await (const chunk of router.answerStream("go")) text += chunk.text ?? "";
  }, /ami router: exa: connection reset/);
  assert.equal(text, "Go was made at Google");
  assert.equal(last.stream, true);
});
