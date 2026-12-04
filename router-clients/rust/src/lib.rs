//! Client for the AMI Router's HTTP API.
//!
//! ```no_run
//! use ami_router_client::{Client, Request};
//!
//! let router = Client::new("http://127.0.0.1:8090", "ami_...");
//! let res = router.search(&Request { query: "go generics".into(), limit: 5, ..Default::default() })?;
//! for r in res.results {
//!     println!("{} {}", r.title, r.url);
//! }
//! # Ok::<(), ami_router_client::Error>(())
//! ```
//!
//! The client blocks; from async code, call it inside `spawn_blocking`.

use serde::{Deserialize, Serialize};
use std::collections::HashMap;
use std::fmt;
use std::io::{self, BufRead, BufReader, Lines, Read, Take};
use ureq::http;

/// Caps an error or reply read, so a runaway body can't exhaust memory.
const MAX_BODY: u64 = 64 << 20;

/// The JSON body every endpoint takes; each reads the fields it needs.
#[derive(Debug, Clone, Default, Serialize)]
pub struct Request {
    pub query: String,
    pub url: String,
    /// The most results or pages; 0 uses the provider's default.
    pub limit: u32,
    /// Skips the routing order and uses only this provider.
    pub provider: String,
    /// Collects a job that returned [`Error::Pending`]; set `provider` to the job's too.
    pub resume_id: String,
    /// Includes the provider's original response as `raw`.
    pub raw: bool,
}

/// A router reply. Fields that don't apply to the endpoint stay empty.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct Response {
    /// The provider that served the request.
    pub provider: String,
    /// Providers that failed first, with their errors.
    pub attempts: Vec<Attempt>,
    /// The crawl or research job's ID.
    pub id: String,
    pub results: Vec<SearchResult>,
    pub page: Option<Page>,
    pub pages: Vec<Page>,
    pub content: String,
    pub citations: Vec<Citation>,
    pub raw: Option<serde_json::Value>,
    pending: bool,
    error: String,
}

/// One piece of a streamed answer or report.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct Chunk {
    pub provider: String,
    /// New text to append.
    pub text: String,
    pub citations: Vec<Citation>,
    /// The research job's ID, when the provider reports one.
    pub id: String,
    pub raw: Option<serde_json::Value>,
}

/// A provider that failed before another served the request.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct Attempt {
    pub provider: String,
    pub error: String,
}

/// One search hit.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct SearchResult {
    pub title: String,
    pub url: String,
    pub snippet: String,
    pub content: String,
}

/// The content of one scraped or crawled URL.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct Page {
    pub url: String,
    pub title: String,
    pub content: String,
}

/// A source an answer or report cites.
#[derive(Debug, Clone, Default, Deserialize)]
#[serde(default)]
pub struct Citation {
    pub title: String,
    pub url: String,
}

/// Why a call failed.
#[derive(Debug)]
pub enum Error {
    /// The router couldn't serve the request. `status` is the HTTP status, or
    /// 200 for a stream that failed partway.
    Router {
        status: u16,
        message: String,
        attempts: Vec<Attempt>,
    },
    /// A crawl or research job outlasted the router's long timeout. It keeps
    /// running at `provider`: collect it with `resume_id: id` and that `provider`.
    Pending { provider: String, id: String },
    /// The request didn't reach the router, or its reply couldn't be read.
    Transport(ureq::Error),
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Error::Router { message, .. } => write!(f, "ami router: {message}"),
            Error::Pending { provider, id } => {
                write!(f, "ami router: job {id} still running at {provider}")
            }
            Error::Transport(e) => write!(f, "ami router: {e}"),
        }
    }
}

impl std::error::Error for Error {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Error::Transport(e) => Some(e),
            _ => None,
        }
    }
}

impl From<ureq::Error> for Error {
    fn from(e: ureq::Error) -> Self {
        Error::Transport(e)
    }
}

impl From<serde_json::Error> for Error {
    fn from(e: serde_json::Error) -> Self {
        Error::Transport(ureq::Error::Json(e))
    }
}

impl Response {
    /// Returns the failure a 2xx reply or the stream's last event reports.
    fn check(self, status: u16) -> Result<Self, Error> {
        if self.pending {
            return Err(Error::Pending {
                provider: self.provider,
                id: self.id,
            });
        }

        if !self.error.is_empty() {
            return Err(Error::Router {
                status,
                message: self.error,
                attempts: self.attempts,
            });
        }

        Ok(self)
    }
}

/// Calls one router with one API key from its dashboard. Cloning is cheap and
/// shares the connection pool, so clone it into `spawn_blocking`.
#[derive(Clone)]
pub struct Client {
    base_url: String,
    auth: String,
    agent: ureq::Agent,
}

// Not derived: that would print the API key.
impl fmt::Debug for Client {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("Client")
            .field("base_url", &self.base_url)
            .finish_non_exhaustive()
    }
}

impl Client {
    /// `base_url` is the router's address, such as `http://127.0.0.1:8090`.
    pub fn new(base_url: &str, api_key: &str) -> Self {
        let config = ureq::Agent::config_builder()
            .http_status_as_error(false)
            .build();

        Self::with_agent(base_url, api_key, config.into())
    }

    /// Like [`Client::new`], with your own agent, for timeouts, a proxy or TLS
    /// settings. Build it with `http_status_as_error(false)`, or error replies
    /// lose the router's message and attempts.
    pub fn with_agent(base_url: &str, api_key: &str, agent: ureq::Agent) -> Self {
        Client {
            base_url: base_url.trim_end_matches('/').to_string(),
            auth: format!("Bearer {api_key}"),
            agent,
        }
    }

    /// POST /v1/search: `results`.
    pub fn search(&self, req: &Request) -> Result<Response, Error> {
        self.call("search", req)
    }

    /// POST /v1/scrape: `page`.
    pub fn scrape(&self, req: &Request) -> Result<Response, Error> {
        self.call("scrape", req)
    }

    /// POST /v1/crawl: `pages` and `id`.
    pub fn crawl(&self, req: &Request) -> Result<Response, Error> {
        self.call("crawl", req)
    }

    /// POST /v1/answer: `content` and `citations`.
    pub fn answer(&self, req: &Request) -> Result<Response, Error> {
        self.call("answer", req)
    }

    /// POST /v1/research: `content`, `citations` and `id`.
    pub fn research(&self, req: &Request) -> Result<Response, Error> {
        self.call("research", req)
    }

    /// Streams an answer as it's generated.
    pub fn answer_stream(&self, req: &Request) -> Result<Stream, Error> {
        self.stream("answer", req)
    }

    /// Streams a research report as it's written.
    pub fn research_stream(&self, req: &Request) -> Result<Stream, Error> {
        self.stream("research", req)
    }

    /// GET /v1/providers: the routing order for each endpoint.
    pub fn providers(&self) -> Result<HashMap<String, Vec<String>>, Error> {
        let url = format!("{}/v1/providers", self.base_url);
        let res = self
            .agent
            .get(url)
            .header("Authorization", &self.auth)
            .call()?;

        Ok(ok(res)?
            .body_mut()
            .with_config()
            .limit(MAX_BODY)
            .read_json()?)
    }

    fn post(
        &self,
        endpoint: &str,
        req: &Request,
        stream: bool,
    ) -> Result<http::Response<ureq::Body>, Error> {
        #[derive(Serialize)]
        struct Body<'a> {
            #[serde(flatten)]
            req: &'a Request,
            stream: bool,
        }

        let url = format!("{}/v1/{endpoint}", self.base_url);
        let res = self
            .agent
            .post(url)
            .header("Authorization", &self.auth)
            .send_json(Body { req, stream })?;

        ok(res)
    }

    fn call(&self, endpoint: &str, req: &Request) -> Result<Response, Error> {
        let mut res = self.post(endpoint, req, false)?;
        let status = res.status().as_u16();
        let out: Response = res.body_mut().with_config().limit(MAX_BODY).read_json()?;

        out.check(status)
    }

    fn stream(&self, endpoint: &str, req: &Request) -> Result<Stream, Error> {
        let mut res = self.post(endpoint, req, true)?;
        let sse = res
            .headers()
            .get("content-type")
            .and_then(|v| v.to_str().ok())
            .is_some_and(|v| v.to_ascii_lowercase().starts_with("text/event-stream"));

        // A job still pending before the first chunk comes back as plain JSON.
        if !sse {
            let status = res.status().as_u16();
            res.body_mut()
                .with_config()
                .limit(MAX_BODY)
                .read_json::<Response>()?
                .check(status)?;

            return Ok(Stream {
                lines: None,
                event: String::new(),
                data: Vec::new(),
            });
        }

        let lines = BufReader::new(res.into_body().into_reader().take(MAX_BODY)).lines();

        Ok(Stream {
            lines: Some(lines),
            event: String::new(),
            data: Vec::new(),
        })
    }
}

/// Turns a non-2xx reply into [`Error::Router`].
fn ok(mut res: http::Response<ureq::Body>) -> Result<http::Response<ureq::Body>, Error> {
    if res.status().is_success() {
        return Ok(res);
    }

    let status = res.status().as_u16();
    let body = res.body_mut().with_config().limit(MAX_BODY).read_to_vec()?;
    // Lossy, so an error page in another encoding still reports its status.
    let text = String::from_utf8_lossy(&body);
    // A proxy in front of the router may answer with HTML instead of JSON.
    let out: Response = serde_json::from_str(&text).unwrap_or_default();
    let message = if out.error.is_empty() {
        format!("HTTP {status}: {text}")
    } else {
        out.error
    };

    Err(Error::Router {
        status,
        message,
        attempts: out.attempts,
    })
}

/// The chunks of a streamed answer or report. It ends after the last chunk,
/// or with an error if the stream failed partway. Dropping it closes the connection.
pub struct Stream {
    // Take caps the stream, so a runaway body can't exhaust memory.
    lines: Option<Lines<BufReader<Take<ureq::BodyReader<'static>>>>>,
    // The event being read: its name and data lines, sent on at the blank line that ends it.
    event: String,
    data: Vec<String>,
}

impl Iterator for Stream {
    type Item = Result<Chunk, Error>;

    fn next(&mut self) -> Option<Self::Item> {
        let item = self.read().transpose();
        if !matches!(item, Some(Ok(_))) {
            self.lines = None; // ended or failed: don't read on
        }

        item
    }
}

impl Stream {
    /// Reads lines until the next chunk, or the `done` event that ends the stream.
    fn read(&mut self) -> Result<Option<Chunk>, Error> {
        let Stream { lines, event, data } = self;
        let Some(lines) = lines.as_mut() else {
            return Ok(None);
        };
        for line in lines {
            let line = line.map_err(ureq::Error::from)?;
            let line = line.trim_end_matches('\r');
            if let Some(name) = line.strip_prefix("event:") {
                *event = name.trim().to_string();
            } else if let Some(value) = line.strip_prefix("data:") {
                data.push(value.strip_prefix(' ').unwrap_or(value).to_string());
            } else if line.is_empty() && !data.is_empty() {
                return dispatch(event, data);
            } else if line.is_empty() {
                event.clear();
            }
        }

        // Like the Go SDK's reader, a last event without its blank line still counts.
        if !data.is_empty() {
            return dispatch(event, data);
        }

        // The router ends every stream it finishes with the done event.
        let eof = io::Error::new(
            io::ErrorKind::UnexpectedEof,
            "stream ended before the done event",
        );
        Err(ureq::Error::from(eof).into())
    }
}

/// Turns one event into a chunk, or ends the stream at the `done` event. An
/// event's data lines join with newlines, as the SSE spec says.
fn dispatch(event: &mut String, data: &mut Vec<String>) -> Result<Option<Chunk>, Error> {
    let json = data.join("\n");
    data.clear();
    if std::mem::take(event) != "done" {
        return Ok(Some(serde_json::from_str(&json)?));
    }

    serde_json::from_str::<Response>(&json)?.check(200)?;
    Ok(None)
}
