use std::future::Future;
use std::pin::pin;
use std::task::{Context, Poll, Waker};

use super::*;

fn block_on<F: Future>(f: F) -> F::Output {
    let mut f = pin!(f);
    let mut cx = Context::from_waker(Waker::noop());
    loop {
        if let Poll::Ready(v) = f.as_mut().poll(&mut cx) {
            return v;
        }
    }
}

struct Scopes(Vec<String>);

impl Token for Scopes {
    fn can(&self, scope: &str) -> bool {
        grants(&self.0, scope)
    }
}

struct Site;

impl Handlers<Scopes> for Site {
    async fn call(&self, _tok: &Scopes, _name: &str, args: &Map<String, Value>) -> Outcome {
        match arg_str(args, "id").as_str() {
            "missing" => Err(Failure::NotFound),
            "refused" => Err(Failure::Refused {
                body: json!({"error": "invalid", "message": "bad"}),
                message: "bad".into(),
            }),
            "boom" => Err(Failure::Error),
            "list" => Ok(json!([1, 2])),
            id => Ok(json!({"ok": true, "id": id})),
        }
    }
}

fn post(tok: &Scopes, body: &str) -> Reply {
    block_on(serve(
        &Site,
        tok,
        &Info {
            title: "Demo".into(),
            version: "1".into(),
        },
        body.as_bytes(),
    ))
}

fn body(tok: &Scopes, text: &str) -> Value {
    post(tok, text).body.unwrap_or(Value::Null)
}

fn owned(s: &[String]) -> Scopes {
    Scopes(s.to_vec())
}

#[test]
fn the_contract_is_valid_and_the_flags_follow_the_preset() {
    let c = contract();
    assert!(!c.tools.is_empty());
    let rec = c
        .preset(RECOMMENDED)
        .map(|p| p.scopes.clone())
        .unwrap_or_default();
    let flagged: Vec<&str> = c
        .tools
        .iter()
        .filter(|t| t.recommended)
        .map(|t| t.name.as_str())
        .collect();
    let granted: Vec<&str> = c.tools_for(&rec).iter().map(|t| t.name.as_str()).collect();
    assert_eq!(flagged, granted);
}

#[test]
fn grants_follows_write_implies_read() {
    assert!(grants::<&str>(&[], ""));
    assert!(grants(&["entries:write"], "entries:read"));
    assert!(!grants(&["entries:read"], "entries:write"));
    assert!(!grants(&["terms:write"], "entries:read"));
}

#[test]
fn check_handlers_finds_missing_and_unknown_names() {
    let all: Vec<&str> = contract().tools.iter().map(|t| t.name.as_str()).collect();
    assert!(check_handlers(&all).is_ok());
    let Err(e) = check_handlers(&all[1..]) else {
        panic!("missing")
    };
    assert!(e.contains("manifest"), "{e}");
    let mut extra = all.clone();
    extra.push("not_in_contract");
    assert!(check_handlers(&extra).is_err());
}

#[test]
fn tools_list_follows_the_scopes() {
    let c = contract();
    let rec = owned(
        &c.preset(RECOMMENDED)
            .map(|p| p.scopes.clone())
            .unwrap_or_default(),
    );
    let b = body(&rec, r#"{"jsonrpc":"2.0","id":1,"method":"tools/list"}"#);
    let names: Vec<&str> = b["result"]["tools"]
        .as_array()
        .map(|a| a.iter().filter_map(|t| t["name"].as_str()).collect())
        .unwrap_or_default();
    let want: Vec<&str> = c
        .tools
        .iter()
        .filter(|t| t.recommended)
        .map(|t| t.name.as_str())
        .collect();
    assert_eq!(names, want);
    assert!(b["result"]["tools"][0].get("scope").is_none());
    let editor = owned(
        &c.preset("editor")
            .map(|p| p.scopes.clone())
            .unwrap_or_default(),
    );
    let b = body(&editor, r#"{"jsonrpc":"2.0","id":1,"method":"tools/list"}"#);
    assert_eq!(
        b["result"]["tools"].as_array().map(Vec::len),
        Some(c.tools.len())
    );
}

#[test]
fn tool_calls() {
    let tok = Scopes(vec!["entries:read".into()]);
    let call = |name: &str, id: &str| {
        body(&tok, &format!(r#"{{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{{"name":"{name}","arguments":{{"id":"{id}"}}}}}}"#))["result"].clone()
    };
    assert_eq!(call("get_entry", "a")["structuredContent"]["id"], "a");
    let r = call("create_entry", "a");
    assert_eq!(r["isError"], true);
    assert_eq!(r["structuredContent"]["scope"], "entries:write");
    assert_eq!(
        call("get_entry", "missing")["structuredContent"]["error"],
        "not_found"
    );
    assert_eq!(
        call("get_entry", "refused")["structuredContent"]["error"],
        "invalid"
    );
    assert_eq!(
        call("get_entry", "boom")["structuredContent"]["error"],
        "error"
    );
    assert_eq!(
        call("get_entry", "list")["structuredContent"]["data"],
        json!([1, 2])
    );
    let b = body(
        &tok,
        r#"{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"nope"}}"#,
    );
    assert_eq!(b["error"]["code"], -32602);
}

#[test]
fn protocol() {
    let tok = Scopes(vec![]);
    let b = body(
        &tok,
        r#"{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}"#,
    );
    assert_eq!(b["result"]["protocolVersion"], "2025-03-26");
    assert_eq!(b["result"]["serverInfo"]["name"], "buildy-site");
    let b = body(
        &tok,
        r#"{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}"#,
    );
    assert_eq!(
        b["result"]["protocolVersion"],
        json!(contract().server.protocol_versions[0])
    );
    let r = post(
        &tok,
        r#"{"jsonrpc":"2.0","method":"notifications/initialized"}"#,
    );
    assert!(r.status == 202 && r.body.is_none());
    assert_eq!(body(&tok, "{nope")["error"]["code"], -32700);
    assert_eq!(
        body(&tok, r#"{"jsonrpc":"1.0","id":1,"method":"ping"}"#)["error"]["code"],
        -32600
    );
    assert_eq!(
        body(
            &tok,
            r#"{"jsonrpc":"2.0","id":1,"method":"resources/list"}"#
        )["error"]["code"],
        -32601
    );
    let b = body(
        &tok,
        r#"[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"x"},{"jsonrpc":"2.0","id":2,"method":"ping"}]"#,
    );
    assert_eq!(b.as_array().map(Vec::len), Some(2));
    let big = " ".repeat(contract().server.max_body_bytes + 1);
    assert_eq!(post(&tok, &big).status, 413);
}

#[test]
fn same_origin_matches_the_host() {
    assert!(same_origin(None, "a.example"));
    assert!(!same_origin(Some("null"), "a.example"));
    assert!(same_origin(Some("https://a.example"), "a.example"));
    assert!(same_origin(Some("http://a.example:8080"), "a.example:8080"));
    assert!(!same_origin(Some("https://evil.example"), "a.example"));
}
