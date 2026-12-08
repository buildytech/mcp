//! The site side of the BuildY MCP contract for Rust sites: the stateless streamable HTTP
//! transport of `/mcp` (every POST is one JSON-RPC message or a batch, answered as
//! `application/json`; no server-sent stream, so GET and DELETE are 405), the scope check and the
//! tool list from the contract (`contract/tools.json` of this repository, compiled in). A site
//! brings its token check and a [`Handlers`] implementation with one arm per contract tool;
//! [`check_handlers`] (call it in a test) refuses a missing or an unknown name.

use std::future::Future;
use std::sync::LazyLock;

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value, json};

/// The contract file as committed.
pub const CONTRACT_JSON: &str = include_str!("../../contract/tools.json");

/// The endpoint on the site origin.
pub const PATH: &str = "/mcp";

/// The contract (`contract/tools.json`).
#[derive(Clone, Debug, Deserialize)]
pub struct Contract {
    pub version: String,
    pub server: ServerInfo,
    pub scopes: Vec<Scope>,
    pub presets: Vec<Preset>,
    pub tools: Vec<Tool>,
}

/// What the initialize answer and the transport use.
#[derive(Clone, Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ServerInfo {
    pub name: String,
    pub path: String,
    pub protocol_versions: Vec<String>,
    pub max_body_bytes: usize,
    pub instructions: String,
}

/// One token scope.
#[derive(Clone, Debug, Deserialize)]
pub struct Scope {
    pub name: String,
    pub description: String,
}

/// A named scope set a host offers when it issues a token.
#[derive(Clone, Debug, Deserialize)]
pub struct Preset {
    pub id: String,
    pub title: String,
    pub description: String,
    pub default: bool,
    pub scopes: Vec<String>,
}

/// One MCP tool. `scope` "" = any valid token.
#[derive(Clone, Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Tool {
    pub name: String,
    pub title: String,
    pub task: String,
    pub description: String,
    pub scope: String,
    pub recommended: bool,
    pub input_schema: Value,
}

/// A tool as `tools/list` shows it.
#[derive(Serialize)]
struct Listed<'a> {
    name: &'a str,
    title: &'a str,
    description: &'a str,
    #[serde(rename = "inputSchema")]
    input_schema: &'a Value,
}

/// The id of the default preset.
pub const RECOMMENDED: &str = "recommended";

static CONTRACT: LazyLock<Contract> = LazyLock::new(|| match parse(CONTRACT_JSON) {
    Ok(c) => c,
    Err(e) => panic!("buildy mcp contract: {e}"),
});

/// The compiled-in contract (checked; the tests of this crate keep it valid).
#[must_use]
pub fn contract() -> &'static Contract {
    &CONTRACT
}

/// Parses and checks a contract.
///
/// # Errors
/// A JSON error or what [`Contract::check`] finds.
pub fn parse(text: &str) -> Result<Contract, String> {
    let c: Contract = serde_json::from_str(text).map_err(|e| e.to_string())?;
    c.check()?;
    Ok(c)
}

/// Whether a set of scopes grants `scope`: "" is granted to any token, and a `:write` scope grants
/// the `:read` scope of the same resource.
#[must_use]
pub fn grants<S: AsRef<str>>(scopes: &[S], scope: &str) -> bool {
    if scope.is_empty() || scopes.iter().any(|s| s.as_ref() == scope) {
        return true;
    }
    scope.strip_suffix(":read").is_some_and(|res| {
        let write = format!("{res}:write");
        scopes.iter().any(|s| s.as_ref() == write)
    })
}

impl Contract {
    /// A preset by id.
    #[must_use]
    pub fn preset(&self, id: &str) -> Option<&Preset> {
        self.presets.iter().find(|p| p.id == id)
    }

    /// A tool by name.
    #[must_use]
    pub fn tool(&self, name: &str) -> Option<&Tool> {
        self.tools.iter().find(|t| t.name == name)
    }

    /// The scope names in contract order.
    #[must_use]
    pub fn scope_names(&self) -> Vec<&str> {
        self.scopes.iter().map(|s| s.name.as_str()).collect()
    }

    /// The tools a token with these scopes sees in `tools/list`, in contract order.
    #[must_use]
    pub fn tools_for<S: AsRef<str>>(&self, scopes: &[S]) -> Vec<&Tool> {
        self.tools
            .iter()
            .filter(|t| grants(scopes, &t.scope))
            .collect()
    }

    /// The same checks as the Go package: unique names, known scopes, one default preset
    /// "recommended", no preset with `tokens:write`, recommended flags equal to the preset.
    ///
    /// # Errors
    /// Every problem, one per line.
    pub fn check(&self) -> Result<(), String> {
        let mut errs: Vec<String> = Vec::new();
        if self.server.path != PATH || self.server.protocol_versions.is_empty() {
            errs.push("server: path /mcp and protocolVersions are required".into());
        }
        let known = self.scope_names();
        let mut defaults = 0;
        for p in &self.presets {
            if p.default {
                defaults += 1;
                if p.id != RECOMMENDED {
                    errs.push(format!(
                        "the default preset must be {RECOMMENDED}, not {}",
                        p.id
                    ));
                }
            }
            for s in &p.scopes {
                if !known.contains(&s.as_str()) {
                    errs.push(format!("preset {}: unknown scope {s}", p.id));
                }
                if s == "tokens:write" {
                    errs.push(format!(
                        "preset {}: tokens:write is never part of a preset",
                        p.id
                    ));
                }
            }
        }
        if defaults != 1 {
            errs.push(format!("exactly one default preset, found {defaults}"));
        }
        let rec: &[String] = self
            .preset(RECOMMENDED)
            .map_or(&[], |p| p.scopes.as_slice());
        let mut names: Vec<&str> = Vec::new();
        for t in &self.tools {
            if names.contains(&t.name.as_str()) {
                errs.push(format!("tool {} twice", t.name));
            }
            names.push(&t.name);
            if !t.scope.is_empty() && !known.contains(&t.scope.as_str()) {
                errs.push(format!("tool {}: unknown scope {}", t.name, t.scope));
            }
            if t.recommended != grants(rec, &t.scope) {
                errs.push(format!(
                    "tool {}: recommended flag differs from the preset",
                    t.name
                ));
            }
            if t.input_schema.get("type").and_then(Value::as_str) != Some("object") {
                errs.push(format!("tool {}: inputSchema type must be object", t.name));
            }
        }
        if errs.is_empty() {
            Ok(())
        } else {
            Err(errs.join("\n"))
        }
    }
}

/// Checks a site's handled tool names against the contract (call it in a test).
///
/// # Errors
/// The missing and the unknown names.
pub fn check_handlers(handled: &[&str]) -> Result<(), String> {
    let c = contract();
    let mut errs: Vec<String> = c
        .tools
        .iter()
        .filter(|t| !handled.contains(&t.name.as_str()))
        .map(|t| format!("no handler for the contract tool {}", t.name))
        .collect();
    errs.extend(handled.iter().filter(|n| c.tool(n).is_none()).map(|n| {
        format!("handler {n} is not in the contract (add it to contract/tools.json first)")
    }));
    if errs.is_empty() {
        Ok(())
    } else {
        Err(errs.join("\n"))
    }
}

/// A site's authenticated API token.
pub trait Token {
    /// Whether the token grants `scope` (a `:write` scope grants the matching `:read`).
    fn can(&self, scope: &str) -> bool;
}

/// Why a tool did not answer.
#[derive(Debug)]
pub enum Failure {
    /// The contract's `not_found` tool error.
    NotFound,
    /// A refusal: the body for `structuredContent` and a short message for the text.
    Refused { body: Value, message: String },
    /// Anything else: a generic error (the site logs it).
    Error,
}

/// A tool's answer.
pub type Outcome = Result<Value, Failure>;

/// The site's tools: one arm per contract tool name.
pub trait Handlers<T: Token> {
    /// Runs the tool `name` (the scope is already checked).
    fn call(
        &self,
        tok: &T,
        name: &str,
        args: &Map<String, Value>,
    ) -> impl Future<Output = Outcome> + Send;
}

/// The site's name and version for `serverInfo`.
#[derive(Clone, Debug, Default)]
pub struct Info {
    pub title: String,
    pub version: String,
}

/// What to answer: the status and a JSON body (`None`: 202 with no content).
#[derive(Debug)]
pub struct Reply {
    pub status: u16,
    pub body: Option<Value>,
}

/// The error body every BuildY site answers for a token without a tool's scope.
#[must_use]
pub fn forbidden(scope: &str) -> Value {
    json!({"error": "forbidden", "message": format!("the token lacks the scope {scope}"), "scope": scope})
}

/// The 403 body of a refused cross-origin request.
#[must_use]
pub fn cross_origin() -> Value {
    json!({"error": "forbidden", "message": "cross-origin requests to /mcp are refused"})
}

/// The 405 body for GET and DELETE (answer it with `Allow: POST`).
#[must_use]
pub fn not_allowed() -> Value {
    json!({"error": "method_not_allowed", "message": "POST JSON-RPC messages to /mcp (no server-sent stream)"})
}

/// Rejects a browser page of another origin (DNS rebinding): an Origin header, when sent, must be
/// this host.
#[must_use]
pub fn same_origin(origin: Option<&str>, host: &str) -> bool {
    match origin {
        None | Some("") => true,
        Some("null") => false,
        Some(o) => o
            .split_once("://")
            .map(|(_, rest)| rest.split('/').next().unwrap_or_default())
            .is_some_and(|h| h.eq_ignore_ascii_case(host)),
    }
}

fn tool_error(v: Value, msg: &str) -> Value {
    json!({"isError": true, "content": [{"type": "text", "text": format!("{msg}\n{v}")}], "structuredContent": v})
}

/// Answers one POST body for an authenticated token (the site checks the token and the origin
/// first).
pub async fn serve<T: Token + Sync, H: Handlers<T> + Sync>(
    h: &H,
    tok: &T,
    info: &Info,
    body: &[u8],
) -> Reply {
    let c = contract();
    if body.len() > c.server.max_body_bytes {
        return Reply {
            status: 413,
            body: Some(
                json!({"jsonrpc": "2.0", "id": null, "error": {"code": -32600, "message": "the request is too large"}}),
            ),
        };
    }
    let Ok(msg) = serde_json::from_slice::<Value>(body) else {
        return parse_error();
    };
    serve_value(h, tok, info, msg).await
}

/// The answer to a body that is not JSON (JSON-RPC -32700).
#[must_use]
pub fn parse_error() -> Reply {
    Reply {
        status: 200,
        body: Some(
            json!({"jsonrpc": "2.0", "id": null, "error": {"code": -32700, "message": "parse error"}}),
        ),
    }
}

/// Answers a body the site already parsed as JSON (one message or a batch); the site enforces
/// `server.maxBodyBytes` itself then.
pub async fn serve_value<T: Token + Sync, H: Handlers<T> + Sync>(
    h: &H,
    tok: &T,
    info: &Info,
    msg: Value,
) -> Reply {
    match msg {
        Value::Array(batch) => {
            if batch.is_empty() {
                return parse_error();
            }
            let mut out = Vec::new();
            for req in &batch {
                if let Some(resp) = handle(h, tok, info, req).await {
                    out.push(resp);
                }
            }
            if out.is_empty() {
                Reply {
                    status: 202,
                    body: None,
                }
            } else {
                Reply {
                    status: 200,
                    body: Some(Value::Array(out)),
                }
            }
        }
        req @ Value::Object(_) => match handle(h, tok, info, &req).await {
            Some(resp) => Reply {
                status: 200,
                body: Some(resp),
            },
            None => Reply {
                status: 202,
                body: None,
            },
        },
        _ => parse_error(),
    }
}

/// Answers one JSON-RPC message (`None` = a notification or a response: nothing to send).
async fn handle<T: Token + Sync, H: Handlers<T> + Sync>(
    h: &H,
    tok: &T,
    info: &Info,
    req: &Value,
) -> Option<Value> {
    let c = contract();
    let id = req.get("id").filter(|v| !v.is_null())?.clone();
    let ok = |result: Value| json!({"jsonrpc": "2.0", "id": id, "result": result});
    let err = |code: i64, message: &str| json!({"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": message}});
    let method = req
        .get("method")
        .and_then(Value::as_str)
        .unwrap_or_default();
    if req.get("jsonrpc").and_then(Value::as_str) != Some("2.0") || method.is_empty() {
        return Some(err(-32600, "invalid request"));
    }
    let params = req.get("params").cloned().unwrap_or(Value::Null);
    Some(match method {
        "initialize" => {
            let asked = params
                .get("protocolVersion")
                .and_then(Value::as_str)
                .unwrap_or_default();
            let versions = &c.server.protocol_versions;
            let v = versions.iter().find(|v| *v == asked).or(versions.first());
            ok(json!({
                "protocolVersion": v,
                "capabilities": {"tools": {"listChanged": false}},
                "serverInfo": {"name": c.server.name, "title": info.title, "version": info.version},
                "instructions": c.server.instructions,
            }))
        }
        "ping" => ok(json!({})),
        "tools/list" => {
            let list: Vec<Listed<'_>> = c
                .tools
                .iter()
                .filter(|t| t.scope.is_empty() || tok.can(&t.scope))
                .map(|t| Listed {
                    name: &t.name,
                    title: &t.title,
                    description: &t.description,
                    input_schema: &t.input_schema,
                })
                .collect();
            ok(json!({"tools": list}))
        }
        "tools/call" => {
            let Some(name) = params.get("name").and_then(Value::as_str) else {
                return Some(err(-32602, "invalid params"));
            };
            let Some(def) = c.tool(name) else {
                return Some(err(-32602, &format!("unknown tool {name}")));
            };
            let args = params
                .get("arguments")
                .and_then(Value::as_object)
                .cloned()
                .unwrap_or_default();
            ok(call(h, tok, def, &args).await)
        }
        _ => err(-32601, &format!("method not found: {method}")),
    })
}

/// Runs a tool: its result as structured content and JSON text, or a tool error.
async fn call<T: Token + Sync, H: Handlers<T> + Sync>(
    h: &H,
    tok: &T,
    def: &Tool,
    args: &Map<String, Value>,
) -> Value {
    if !def.scope.is_empty() && !tok.can(&def.scope) {
        return tool_error(forbidden(&def.scope), "forbidden");
    }
    match h.call(tok, &def.name, args).await {
        Ok(v) => {
            let structured = if v.is_object() {
                v.clone()
            } else {
                json!({"data": v})
            };
            json!({"content": [{"type": "text", "text": v.to_string()}], "structuredContent": structured})
        }
        Err(Failure::NotFound) => tool_error(
            json!({"error": "not_found", "message": "no such record (or the token cannot see it)"}),
            "not found",
        ),
        Err(Failure::Refused { body, message }) => tool_error(body, &message),
        Err(Failure::Error) => tool_error(
            json!({"error": "error", "message": "the site could not do it"}),
            "error",
        ),
    }
}

/// A trimmed string argument ("" when missing or not a string).
#[must_use]
pub fn arg_str(args: &Map<String, Value>, k: &str) -> String {
    args.get(k)
        .and_then(Value::as_str)
        .unwrap_or_default()
        .trim()
        .to_owned()
}

/// An integer argument (0 when missing).
#[must_use]
pub fn arg_int(args: &Map<String, Value>, k: &str) -> i64 {
    args.get(k).and_then(Value::as_f64).map_or(0, |f| {
        #[allow(clippy::cast_possible_truncation)]
        let n = f as i64;
        n
    })
}

/// An object argument (empty when missing).
#[must_use]
pub fn arg_obj(args: &Map<String, Value>, k: &str) -> Map<String, Value> {
    args.get(k)
        .and_then(Value::as_object)
        .cloned()
        .unwrap_or_default()
}

#[cfg(test)]
mod tests;
