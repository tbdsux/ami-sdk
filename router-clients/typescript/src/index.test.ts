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
  // Other cases, reached with a baseURL that adds the prefix.
  "/ok/v1/answer": [200, "text/event-stream", 'data: {"provider":"exa","text":"Go"}\n\nevent: done\ndata: {"provider":"exa"}'],
  "/cut/v1/answer": [200, "text/event-stream", 'data: {"provider":"exa","text":"Go was "}\n\n'],
  "/null/v1/search": [502, "application/json", "null"],
  "/html/v1/search": [200, "text/html", "<html>proxy login</html>"],
  "/v1/providers": [200, "application/json", '{"search":["serper","exa"]}'],
  // One chunk's JSON split over two data lines, as the SSE spec allows.
  "/multi/v1/answer": [
    200,
    "text/event-stream",
    'data: {"provider":"exa",\ndata: "text":"Go"}\n\nevent: done\ndata: {"provider":"exa"}\n\n',
  ],
  "/empty/v1/search": [200, "application/json", ""],
};

let server: Server;
let router: Client;
let last: Record<string, unknown> | undefined; // the last request body

before(async () => {
  server = createServer(async (req, res) => {
    let body = "";
    for await (const part of req) body += part;
    last = body ? JSON.parse(body) : undefined;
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
  assert.equal(last?.stream, true);
});

test("stream that ends cleanly, without a trailing newline", async () => {
  const ok = new Client({ apiKey: "k", baseURL: `${router.baseURL}/ok/` });
  const chunks = [];
  for await (const chunk of ok.answerStream("go")) chunks.push(chunk.text);
  assert.deepEqual(chunks, ["Go"]);
});

test("stream cut off before the done event", async () => {
  const cut = new Client({ apiKey: "k", baseURL: `${router.baseURL}/cut` });
  await assert.rejects(async () => {
    for await (const _ of cut.answerStream("go"));
  }, /stream ended before the done event/);
});

test("error replies that aren't JSON objects", async () => {
  for (const [prefix, status] of [["null", 502], ["html", 200]] as const) {
    const c = new Client({ apiKey: "k", baseURL: `${router.baseURL}/${prefix}` });
    await assert.rejects(c.search("go"), (e) => e instanceof RouterError && e.status === status);
  }
});

test("fetch is called unbound, as browsers require", async () => {
  const unbound = new Client({
    apiKey: "k",
    baseURL: router.baseURL,
    fetch(this: unknown, ...args: Parameters<typeof fetch>) {
      assert.equal(this, undefined);
      return fetch(...args);
    },
  });
  assert.deepEqual(await unbound.providers(), { search: ["serper", "exa"] });
  assert.equal(last, undefined); // GET sends no body
});

test("an event's data split over several lines", async () => {
  const multi = new Client({ apiKey: "k", baseURL: `${router.baseURL}/multi` });
  const chunks = [];
  for await (const chunk of multi.answerStream("go")) chunks.push(chunk.text);
  assert.deepEqual(chunks, ["Go"]);
});

test("an empty reply", async () => {
  const empty = new Client({ apiKey: "k", baseURL: `${router.baseURL}/empty` });
  await assert.rejects(empty.search("go"), /ami router: empty reply/);
});
