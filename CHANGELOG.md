# Changelog

## 0.2.0

Go module release with Site variables. The MCP contract (`contract/tools.json`, version 0.1.0) and the Rust
crate `buildy-mcp` 0.1.0 are unchanged, so servers and starters on 0.1.0 stay compatible.

- Site variables: package `macros` and command `cmd/macros` (find and fill `[[name]]` / `[[name|default]]`,
  `\[[` escape, `macros.json` values with sources, types and groups, context kinds, context-correct escaping,
  registry, re-apply with recorded places, a remote mode over the existing entry and settings tools). No contract
  change. See docs/macros.md.

## 0.1.0

First release: the site-level MCP server of BuildY managed starters as one contract.

- `contract/tools.json` (with `contract/contract.schema.json`): server info, 14 scopes, the
  `recommended` (default), `read` and `editor` presets, 28 tools with title, task, description,
  scope, `recommended` flag and input schema. No preset grants `tokens:write`.
- Go: `github.com/buildytech/mcp/contract` (presets, `Grants`, tool filtering) and
  `github.com/buildytech/mcp/go` (stateless streamable-HTTP JSON-RPC: initialize, ping,
  tools/list filtered by scope, tools/call, batches, structured tool errors).
- Rust: crate `buildy-mcp` with the same contract and transport.
- `docs/mcp-tools.md` and the SKILL.md roadmap generated from the contract, checked in CI.
- Black-box conformance suite (`conformance/`), run nightly against both starters (`compat`).
- `scripts/site-skill.ts`: a per-site skill generated from a site's live manifest.
- Tools new in this release compared with the starters' previous built-in server:
  `create_comment`; `create_entry`/`update_entry` take the product metadata of services
  (`stage`, action labels and links); `get_dictionary` returns the site's UI strings.
