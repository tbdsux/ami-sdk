// Client for the AMI Router's HTTP API. No dependencies: it needs a global
// fetch (Node 18+, Deno, Bun, browsers).
//
//   import { Client } from "ami-router";
//   const router = new Client({ apiKey: "ami_...", baseURL: "http://127.0.0.1:8090" });
//   const { results } = await router.search("go generics", { limit: 5 });
//
// Every method resolves to the router's JSON reply: see the router's README
// for its fields. Every options object also takes `provider`, `raw` and `signal`.

/** A request the router could not serve. `body` has `error` and the failed `attempts`. */
export class RouterError extends Error {
  constructor(status, body) {
    super(`ami router: ${body.error ?? JSON.stringify(body)}`);
    this.name = "RouterError";
    this.status = status; // 200 for a stream that failed partway
    this.body = body;
  }
}

/**
 * A crawl or research job that outlasted the router's long timeout. It keeps
 * running at the provider: collect it with `{ resumeId: e.id, provider: e.provider }`.
 */
export class PendingError extends RouterError {
  constructor(body) {
    super(202, { error: `job ${body.id} still running at ${body.provider}`, ...body });
    this.name = "PendingError";
    this.id = body.id;
    this.provider = body.provider;
  }
}

export class Client {
  /** `fetch` defaults to the global one; pass your own for retries or a proxy. */
  constructor({ apiKey, baseURL = "http://127.0.0.1:8090", fetch = globalThis.fetch }) {
    this.apiKey = apiKey;
    this.baseURL = baseURL.replace(/\/+$/, "");
    this.fetch = fetch;
  }

  /** POST /v1/search: `results`. */
  search(query, { limit, ...opts } = {}) {
    return this.#post("search", { query, limit }, opts);
  }

  /** POST /v1/scrape: `page`. */
  scrape(url, opts = {}) {
    return this.#post("scrape", { url }, opts);
  }

  /** POST /v1/crawl: `pages` and `id`. Throws PendingError for a long job. */
  crawl(url, { limit, resumeId, ...opts } = {}) {
    return this.#post("crawl", { url, limit, resume_id: resumeId }, opts);
  }

  /** POST /v1/answer: `content` and `citations`. */
  answer(query, opts = {}) {
    return this.#post("answer", { query }, opts);
  }

  /** POST /v1/research: `content`, `citations` and `id`. Throws PendingError for a long job. */
  research(query, { resumeId, ...opts } = {}) {
    return this.#post("research", { query, resume_id: resumeId }, opts);
  }

  /** Yields the chunks of a streamed answer: `text`, `citations`, `provider`. */
  answerStream(query, opts = {}) {
    return this.#stream("answer", { query }, opts);
  }

  /** Yields the chunks of a streamed report: `text`, `citations`, `id`, `provider`. */
  researchStream(query, { resumeId, ...opts } = {}) {
    return this.#stream("research", { query, resume_id: resumeId }, opts);
  }

  /** GET /v1/providers: the routing order for each endpoint. */
  async providers({ signal } = {}) {
    return (await this.#send("GET", "/v1/providers", undefined, signal)).json();
  }

  async #send(method, path, body, signal) {
    const res = await this.fetch(this.baseURL + path, {
      method,
      signal,
      headers: { Authorization: `Bearer ${this.apiKey}`, "Content-Type": "application/json" },
      body: body && JSON.stringify(body),
    });
    if (!res.ok) throw new RouterError(res.status, parse(await res.text()));
    return res;
  }

  async #post(endpoint, body, { provider, raw, signal }) {
    const res = await this.#send("POST", `/v1/${endpoint}`, { ...body, provider, raw }, signal);
    return check(await res.json());
  }

  async *#stream(endpoint, body, { provider, raw, signal }) {
    const res = await this.#send("POST", `/v1/${endpoint}`, { ...body, provider, raw, stream: true }, signal);
    // A job still pending before the first chunk comes back as plain JSON.
    if (!res.headers.get("content-type")?.startsWith("text/event-stream")) {
      check(await res.json());
      return;
    }

    let event = "";
    let buf = "";
    for await (const text of res.body.pipeThrough(new TextDecoderStream())) {
      const lines = (buf + text).split("\n");
      buf = lines.pop();
      for (const line of lines.map((l) => l.replace(/\r$/, ""))) {
        if (line.startsWith("event:")) event = line.slice(6).trim();
        else if (line === "") event = "";
        else if (line.startsWith("data:")) {
          const data = JSON.parse(line.slice(5));
          if (event === "done") {
            check(data, 200);
            return;
          }
          yield data;
        }
      }
    }
  }
}

/** Throws the failure a 2xx reply or stream event reports, else returns it. */
function check(body, status = 200) {
  if (body.pending) throw new PendingError(body);
  if (body.error) throw new RouterError(status, body);
  return body;
}

/** An error reply as an object, even when a proxy in front sent HTML. */
function parse(text) {
  try {
    return JSON.parse(text);
  } catch {
    return { error: text };
  }
}
