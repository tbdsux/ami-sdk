use ami_router_client::{Client, Error, Request};
use serde_json::{Value, json};
use std::io::{BufRead, BufReader, Read, Write};
use std::net::TcpListener;
use std::thread::{self, JoinHandle};

/// Serves one reply the way the real router does, and returns the client and
/// a handle that yields the request's lowercased headers and its JSON body.
fn serve(
    status: &str,
    content_type: &str,
    body: impl AsRef<[u8]>,
) -> (Client, JoinHandle<(String, Value)>) {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let url = format!("http://{}", listener.local_addr().unwrap());
    let body = body.as_ref();
    let mut reply = format!(
        "HTTP/1.1 {status}\r\nContent-Type: {content_type}\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
        body.len()
    )
    .into_bytes();
    reply.extend_from_slice(body);

    let got = thread::spawn(move || {
        let (mut conn, _) = listener.accept().unwrap();
        let mut reader = BufReader::new(conn.try_clone().unwrap());
        let (mut request, mut len) = (String::new(), 0);
        loop {
            let mut line = String::new();
            reader.read_line(&mut line).unwrap();
            if let Some(v) = line.to_ascii_lowercase().strip_prefix("content-length:") {
                len = v.trim().parse().unwrap();
            }
            request.push_str(&line);
            if line == "\r\n" {
                break;
            }
        }

        let mut body = vec![0; len];
        reader.read_exact(&mut body).unwrap();
        conn.write_all(&reply).unwrap();
        (
            request.to_ascii_lowercase(),
            serde_json::from_slice(&body).unwrap(),
        )
    });

    (Client::new(&url, "k"), got)
}

#[test]
fn search() {
    let (router, got) = serve(
        "200 OK",
        "application/json",
        r#"{"provider":"serper","attempts":[{"provider":"exa","error":"exa: HTTP 429"}],"results":[{"title":"Go","url":"https://go.dev"}]}"#,
    );

    let req = Request {
        query: "go".into(),
        limit: 3,
        provider: "serper".into(),
        ..Default::default()
    };
    let res = router.search(&req).unwrap();
    assert_eq!(res.results[0].url, "https://go.dev");
    assert_eq!(res.attempts[0].provider, "exa");

    let (head, body) = got.join().unwrap();
    assert!(head.contains("authorization: bearer k"), "{head}");
    assert_eq!(
        (&body["query"], &body["limit"], &body["provider"]),
        (&json!("go"), &json!(3), &json!("serper"))
    );
}

#[test]
fn pending_job() {
    let (router, _) = serve(
        "202 Accepted",
        "application/json",
        r#"{"provider":"exa","pending":true,"id":"job1"}"#,
    );

    match router.research(&Request {
        query: "go".into(),
        ..Default::default()
    }) {
        Err(Error::Pending { provider, id }) => {
            assert_eq!((provider.as_str(), id.as_str()), ("exa", "job1"))
        }
        other => panic!("got {other:?}, want a pending job"),
    }
}

#[test]
fn every_provider_failed() {
    let (router, _) = serve(
        "502 Bad Gateway",
        "application/json",
        r#"{"attempts":[{"provider":"firecrawl","error":"down"}],"error":"down"}"#,
    );

    match router.scrape(&Request {
        url: "https://go.dev".into(),
        ..Default::default()
    }) {
        Err(Error::Router {
            status: 502,
            attempts,
            ..
        }) => assert_eq!(attempts[0].provider, "firecrawl"),
        other => panic!("got {other:?}, want HTTP 502"),
    }
}

#[test]
fn stream_fails_partway() {
    let (router, got) = serve(
        "200 OK",
        "text/event-stream",
        "data: {\"provider\":\"exa\",\"text\":\"Go was \"}\n\n\
         data: {\"provider\":\"exa\",\"text\":\"made at Google\"}\n\n\
         event: done\ndata: {\"provider\":\"exa\",\"error\":\"exa: connection reset\"}\n\n",
    );

    let (mut text, mut failed) = (String::new(), None);
    for chunk in router
        .answer_stream(&Request {
            query: "go".into(),
            ..Default::default()
        })
        .unwrap()
    {
        match chunk {
            Ok(c) => text += &c.text,
            Err(e) => failed = Some(e.to_string()),
        }
    }

    assert_eq!(text, "Go was made at Google");
    assert_eq!(failed.as_deref(), Some("ami router: exa: connection reset"));
    assert_eq!(got.join().unwrap().1["stream"], json!(true));
}

#[test]
fn stream_cut_off_before_done() {
    // Also checks the content type is matched case-insensitively.
    let (router, _) = serve(
        "200 OK",
        "Text/Event-Stream",
        "data: {\"provider\":\"exa\",\"text\":\"Go was \"}\n\n",
    );

    let req = Request {
        query: "go".into(),
        ..Default::default()
    };
    let chunks: Vec<_> = router.clone().research_stream(&req).unwrap().collect();
    assert_eq!(chunks[0].as_ref().unwrap().text, "Go was ");
    match &chunks[1] {
        Err(Error::Transport(ureq::Error::Io(e))) => {
            assert_eq!(e.kind(), std::io::ErrorKind::UnexpectedEof)
        }
        other => panic!("got {other:?}, want an unexpected EOF"),
    }
    assert_eq!(chunks.len(), 2);
}

#[test]
fn error_body_that_isnt_utf8() {
    let (router, _) = serve("502 Bad Gateway", "text/html", b"\xff\xfe proxy error");

    match router.search(&Request {
        query: "go".into(),
        ..Default::default()
    }) {
        Err(Error::Router {
            status: 502,
            message,
            ..
        }) => assert!(message.contains("proxy error"), "{message}"),
        other => panic!("got {other:?}, want HTTP 502"),
    }
}

#[test]
fn data_split_over_lines() {
    let (router, _) = serve(
        "200 OK",
        "text/event-stream",
        "data: {\"provider\":\"exa\",\ndata: \"text\":\"Go\"}\n\nevent: done\ndata: {\"provider\":\"exa\"}\n\n",
    );

    let req = Request {
        query: "go".into(),
        ..Default::default()
    };
    let texts: Vec<String> = router
        .answer_stream(&req)
        .unwrap()
        .map(|c| c.unwrap().text)
        .collect();
    assert_eq!(texts, ["Go"]);
}

#[test]
fn debug_hides_the_api_key() {
    let shown = format!("{:?}", Client::new("http://127.0.0.1:8090", "ami_secret"));
    assert!(
        shown.contains("127.0.0.1:8090") && !shown.contains("ami_secret"),
        "{shown}"
    );
}
