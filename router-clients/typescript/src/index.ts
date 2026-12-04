// Client for the AMI Router's HTTP API. No runtime dependencies: it needs a
// global fetch (Node 18+, Deno, Bun, browsers).
//
//   import { Client } from "@tbdhdev/ami-router-client";
//   const router = new Client({ apiKey: "ami_...", baseURL: "http://127.0.0.1:8090" });
//   const { results } = await router.search("go generics", { limit: 5 });
//
// The router leaves out fields that are empty, so most reply fields are optional.

/** A provider that failed before another served the request. */
export interface Attempt {
  provider: string;
  error: string;
}

/** One search hit. */
export interface SearchResult {
  title: string;
  url: string;
  snippet?: string;
  /** The full page text, when the provider returned it. */
  content?: string;
}

/** The content of one scraped or crawled URL. */
export interface Page {
  url: string;
  title?: string;
  content: string;
}

/** A source an answer or report cites. */
export interface Citation {
  title?: string;
  url: string;
}

/** The fields every router reply has. */
export interface Reply {
  /** The provider that served the request. */
  provider?: string;
  /** Providers that failed first, with their errors. */
  attempts?: Attempt[];
  /** The provider's original response, when `raw` was set. */
  raw?: unknown;
}

/** The reply of POST /v1/search. */
export interface SearchReply extends Reply {
  results?: SearchResult[];
}

/** The reply of POST /v1/scrape. */
export interface ScrapeReply extends Reply {
  page: Page;
}

/** The reply of POST /v1/crawl. */
export interface CrawlReply extends Reply {
  /** The crawl job's ID. */
  id?: string;
  pages?: Page[];
}

/** The reply of POST /v1/answer and POST /v1/research. */
export interface AnswerReply extends Reply {
  /** The research job's ID. */
  id?: string;
  content?: string;
  citations?: Citation[];
}

/** One piece of a streamed answer or report. */
export interface Chunk {
  provider: string;
  /** New text to append. */
  text?: string;
  citations?: Citation[];
  /** The research job's ID, when the provider reports one. */
  id?: string;
  raw?: unknown;
}

/** A failed or unfinished reply: the body of a RouterError. */
export interface ErrorReply extends Reply {
  error?: string;
  pending?: boolean;
  id?: string;
}

/** Fields every call takes. */
export interface Options {
  /** Skips the routing order and uses only this provider. */
  provider?: string;
  /** Includes the provider's original response as `raw`. */
  raw?: boolean;
  signal?: AbortSignal;
}

/** Fields that collect a job that threw PendingError. */
export interface ResumeOptions extends Options {
  /** The job's ID; set `provider` to the job's too. */
  resumeId?: string;
}

/** Settings for a Client. */
export interface ClientOptions {
  /** A key from the router's dashboard. */
  apiKey: string;
  /** The router's address; http://127.0.0.1:8090 by default. */
  baseURL?: string;
  /** Defaults to the global fetch; pass your own for retries or a proxy. */
  fetch?: typeof fetch;
}

/** A request the router could not serve. `body` has `error` and the failed `attempts`. */
export class RouterError extends Error {
  /** The HTTP status; 200 for a stream that failed partway. */
  readonly status: number;
  readonly body: ErrorReply;

  constructor(status: number, body: ErrorReply) {
    super(`ami router: ${body.error || JSON.stringify(body)}`);
    this.name = "RouterError";
    this.status = status;
    this.body = body;
  }
}

/**
 * A crawl or research job that outlasted the router's long timeout. It keeps
 * running at the provider: collect it with `{ resumeId: e.id, provider: e.provider }`.
 */
export class PendingError extends RouterError {
  readonly id: string;
  readonly provider: string;

  constructor(body: ErrorReply) {
    super(202, { error: `job ${body.id} still running at ${body.provider}`, ...body });
    this.name = "PendingError";
    this.id = body.id ?? "";
    this.provider = body.provider ?? "";
  }
}

/** Calls one router with one API key. */
export class Client {
  readonly apiKey: string;
  readonly baseURL: string;
  readonly fetch: typeof fetch;

  constructor({ apiKey, baseURL = "http://127.0.0.1:8090", fetch = globalThis.fetch }: ClientOptions) {
    this.apiKey = apiKey;
    this.baseURL = baseURL.replace(/\/+$/, "");
    this.fetch = fetch;
  }

  /** POST /v1/search. */
  search(query: string, { limit, ...opts }: Options & { limit?: number } = {}): Promise<SearchReply> {
    return this.#post("search", { query, limit }, opts);
  }

  /** POST /v1/scrape. */
  scrape(url: string, opts: Options = {}): Promise<ScrapeReply> {
    return this.#post("scrape", { url }, opts);
  }

  /** POST /v1/crawl. Throws PendingError for a long job. */
  crawl(url: string, { limit, resumeId, ...opts }: ResumeOptions & { limit?: number } = {}): Promise<CrawlReply> {
    return this.#post("crawl", { url, limit, resume_id: resumeId }, opts);
  }

  /** POST /v1/answer. */
  answer(query: string, opts: Options = {}): Promise<AnswerReply> {
    return this.#post("answer", { query }, opts);
  }

  /** POST /v1/research. Throws PendingError for a long job. */
  research(query: string, { resumeId, ...opts }: ResumeOptions = {}): Promise<AnswerReply> {
    return this.#post("research", { query, resume_id: resumeId }, opts);
  }

  /** Streams an answer as it's generated. */
  answerStream(query: string, opts: Options = {}): AsyncGenerator<Chunk, void> {
    return this.#stream("answer", { query }, opts);
  }

  /** Streams a research report as it's written. */
  researchStream(query: string, { resumeId, ...opts }: ResumeOptions = {}): AsyncGenerator<Chunk, void> {
    return this.#stream("research", { query, resume_id: resumeId }, opts);
  }

  /** GET /v1/providers: the routing order for each endpoint. */
  async providers({ signal }: { signal?: AbortSignal } = {}): Promise<Record<string, string[]>> {
    const res = await this.#send("GET", "/v1/providers", undefined, signal);
    return check(parse(await res.text()), res.status) as Record<string, string[]>;
  }

  async #send(method: string, path: string, body?: object, signal?: AbortSignal): Promise<Response> {
    const headers: Record<string, string> = { Authorization: `Bearer ${this.apiKey}` };
    if (body) headers["Content-Type"] = "application/json";
    // Called unbound: browsers throw "Illegal invocation" when fetch's `this` isn't the global.
    const fetch = this.fetch;
    const res = await fetch(this.baseURL + path, { method, signal, headers, body: body && JSON.stringify(body) });
    if (!res.ok) throw new RouterError(res.status, parse(await res.text()));
    return res;
  }

  async #post<T>(endpoint: string, body: object, { provider, raw, signal }: Options): Promise<T> {
    const res = await this.#send("POST", `/v1/${endpoint}`, { ...body, provider, raw }, signal);
    return check(parse(await res.text()), res.status) as T;
  }

  async *#stream(endpoint: string, body: object, { provider, raw, signal }: Options): AsyncGenerator<Chunk, void> {
    const res = await this.#send("POST", `/v1/${endpoint}`, { ...body, provider, raw, stream: true }, signal);
    // A job still pending before the first chunk comes back as plain JSON.
    if (!res.body || !res.headers.get("content-type")?.toLowerCase().startsWith("text/event-stream")) {
      check(parse(await res.text()), res.status);
      return;
    }

    for await (const { event, data } of events(res.body)) {
      if (event === "done") {
        check(JSON.parse(data), 200);
        return;
      }
      yield JSON.parse(data);
    }

    throw new RouterError(res.status, { error: "stream ended before the done event" });
  }
}

/** Throws the failure a 2xx reply or stream event reports, else returns it. */
function check(body: ErrorReply, status = 200): ErrorReply {
  if (body.pending) throw new PendingError(body);
  if (body.error) throw new RouterError(status, body);
  return body;
}

/** A reply as an object, even when a proxy in front sent HTML or other non-object text. */
function parse(text: string): ErrorReply {
  try {
    const body: unknown = JSON.parse(text);
    if (body !== null && typeof body === "object" && !Array.isArray(body)) return body;
  } catch {
    // not JSON: fall through
  }
  return { error: text || "empty reply" };
}

/**
 * Yields the server-sent events of a body: each one's name and its data lines
 * joined with "\n", as the SSE spec says.
 */
async function* events(body: ReadableStream<BufferSource>): AsyncGenerator<{ event: string; data: string }> {
  let event = "";
  let data: string[] = [];
  for await (const line of lines(body)) {
    if (line.startsWith("event:")) event = line.slice(6).trim();
    else if (line.startsWith("data:")) data.push(line.slice(5).replace(/^ /, ""));
    else if (line === "") {
      if (data.length) yield { event, data: data.join("\n") };
      event = "";
      data = [];
    }
  }
  // Like the Go SDK's reader, a last event without its blank line still counts.
  if (data.length) yield { event, data: data.join("\n") };
}

/**
 * Yields the lines of a response body, and closes the connection when the
 * caller stops early. It reads by hand because not every browser can iterate
 * a ReadableStream with for await.
 */
async function* lines(body: ReadableStream<BufferSource>): AsyncGenerator<string> {
  const reader = body.pipeThrough(new TextDecoderStream()).getReader();
  let buf = "";
  try {
    for (let r = await reader.read(); !r.done; r = await reader.read()) {
      const parts = (buf + r.value).split("\n");
      buf = parts.pop() ?? "";
      yield* parts.map((l) => l.replace(/\r$/, ""));
    }
    if (buf) yield buf.replace(/\r$/, "");
  } finally {
    reader.cancel().catch(() => {});
  }
}
