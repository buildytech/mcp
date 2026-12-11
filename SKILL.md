---
name: buildy-site-mcp
description: >-
  Roadmap for the MCP server of a BuildY managed site (/mcp on the site origin, Codex v0.4
  records): which tool reads or writes entries (posts, pages, services, cases), images,
  categories and tags, comments, the menu, settings, revisions and the site graph, with scopes,
  paging, versions and metadata rules. Use when editing a BuildY site's content through MCP or
  its REST twin /api/v1, when choosing among manifest, list_entries, get_entry, create_entry,
  update_entry, upload_media, get_graph and the other site tools, or when changing the
  buildytech/mcp contract, its Go or Rust packages or the conformance suite.
---

# BuildY site MCP

A BuildY managed site serves its content at `/mcp` (MCP over streamable HTTP, stateless JSON-RPC)
and the same records at `/api/v1` (OpenAPI at `/api/v1/openapi.json`). This repository is the one
contract for both starters (Go: fastygo/laravel-starter, Rust: fastyrusty/starter):
`contract/tools.json` lists every tool, its arguments, its scope and the token presets. The full
reference is generated: [docs/mcp-tools.md](docs/mcp-tools.md).

Part 1 is for an agent that edits a site. Part 2 is for an agent that changes this repository.

## Part 1: using the tools

### Connect

- The MCP client config holds the URL (`https://<site>/mcp`) and the header
  `Authorization: Bearer bty_...`. The owner creates the token in BuildY Studio (Project settings,
  Connect agent) and pastes the config into the client. Use the server through your MCP client's
  tools. Do not POST to `/mcp` yourself, and never read, copy or print a token from a config file.
- Read a tool's input schema from your MCP client before the first call: the schemas are served by
  the site (`tools/list`) and equal the contract.
- `tools/list` shows only what the token's scopes allow. A missing tool is a scope limit, not a bug.
- If `/mcp` answers a "preview is not running" page, the site is stopped: ask the owner to start
  it (or wait for the automatic start, when the host has it).

### Roadmap

<!-- roadmap:start (generated from contract/tools.json by scripts/gen-docs.ts) -->

| Task | Tool | Scope | Recommended |
| --- | --- | --- | --- |
| Which kinds exist and which fields and metadata keys each one takes | `manifest` | any token | yes |
| Find records (filter by kind, status, q; never guess an id) | `list_entries` | any token | yes |
| Read one record: full Markdown and its version | `get_entry` | any token | yes |
| Add a record (a draft unless you set status published) | `create_entry` | `entries:write` | yes |
| Change the fields you send; the others stay | `update_entry` | `entries:write` | yes |
| Remove a record (its last snapshot stays in the revisions) | `delete_entry` | `entries:write` | yes |
| Add a PNG, JPEG or WebP image | `upload_media` | `media:write` | yes |
| Find an image that is already on the site | `list_media` | `entries:read` | yes |
| Find categories and tags | `list_terms` | any token | yes |
| Read one category or tag | `get_term` | any token | yes |
| See the taxonomies with their terms | `list_taxonomies` | any token | yes |
| Add a category or tag | `create_term` | `terms:write` |  |
| Rename a category or tag | `update_term` | `terms:write` |  |
| Remove a category or tag | `delete_term` | `terms:write` |  |
| Read the comments on a post | `list_comments` | any token | yes |
| Read one comment | `get_comment` | any token | yes |
| Reply as the site owner (approved at once) | `create_comment` | `comments:write` |  |
| Approve, hold, mark spam or edit a comment | `update_comment` | `comments:write` |  |
| Remove a comment | `delete_comment` | `comments:write` |  |
| See which pages the primary menu shows | `list_menus` | any token | yes |
| Read the primary menu | `get_menu` | any token | yes |
| Reorder the primary menu (pages only) | `update_menu` | `menus:write` |  |
| Site title, description and language | `get_settings` | any token | yes |
| Change the site description | `update_settings` | `settings:write` |  |
| Read the interface strings (read only) | `get_dictionary` | any token | yes |
| See who changed a record and when | `list_revisions` | `revisions:read` | yes |
| Read an old snapshot of a record | `get_revision` | `revisions:read` | yes |
| Find orphans, unlinked pages and where a new page fits | `get_graph` | `graph:read` | yes |
| See which runtime content types exist and their fields | `list_content_types` | `types:read` |  |
| Read one content type's fields before writing its records | `get_content_type` | `types:read` |  |
| Add a new kind of record with its own fields | `create_content_type` | `types:write` |  |
| Rename a type or change its fields | `update_content_type` | `types:write` |  |
| Remove a type and all its records | `delete_content_type` | `types:write` |  |
| Undo changes: put an entry back to an old snapshot | `restore_revision` | `entries:write` | yes |
| Remove an uploaded image | `delete_media` | `media:write` | yes |
| Read one settings value by key | `get_setting` | `settings:read` | yes |
| Change one settings value by key | `set_setting` | `settings:write` |  |

<!-- roadmap:end -->

"Recommended" is the default token preset in Studio: it reads everything, writes entries and
uploads images. Categories and tags, comments, the menu and settings need the Full editor preset
(or custom scopes).

### Lists and paging

Lists take `page` (from 1) and `per_page` (at most 100, default 50) and answer `data`, `page`,
`per_page`, `total`. Keep paging until `page * per_page >= total`. `list_entries` also takes
`kind`, `status` (`draft`, `published`, `archived`) and `q` (title contains). Filter, then read by
id; never guess an id or a slug.

### Read, then write

1. `manifest` first: the kinds this site has (`post`, `page`, `service`, `case` and content types)
   and, per kind, its fields. Fields with `namespace: "metadata"` are the writable metadata keys
   and their value types (`string`, `boolean`, `integer`, `date` YYYY-MM-DD, `media` a `/media/...`
   path, `href` a path on this site or an http(s) URL, `id` a record id).
2. `list_entries` with `kind` and `q`, then `get_entry` for the id you will change.
3. Send only the fields that change: `create_entry` / `update_entry` take `{entry: {...}}`, with
   `kind` and `title` inside `entry`. `kind` cannot change. A missing slug is made from the title.
4. `status` defaults to `draft`, which the public site hides. Publish with `status: "published"`;
   `archived` exists on `post` only.
5. Metadata is `{key: {value: ...}}`, only with keys the manifest declares for the kind. An
   unknown key is refused (`invalid`); an empty value clears the key. Example:

   ```json
   {"entry": {"kind": "service", "title": "BuildY", "status": "published",
     "metadata": {"stage": {"value": "Beta"}, "action_label": {"value": "Try it"},
                  "action_href": {"value": "/contact"}}}}
   ```

6. Content is Markdown and is trimmed. Link to other pages by their public path so `get_graph`
   sees the edge.

### Versions, revisions, conflicts

- Every save from any source (MCP, REST, Studio, the built-in agent, the site admin) bumps the
  entry's `version` and keeps a revision (`list_revisions` with `entry_id`, then `get_revision`).
- By default the last write wins. A site in strict mode answers a stale `version` with a
  `conflict` tool error that carries a diff: read the entry again, merge, retry with the new
  version. Do not retry the same body.
- `delete_entry` removes the row; the last snapshot stays in the revisions.

### Scope gotchas

- Without `entries:read` (or `entries:write`), lists hide drafts: a new draft that "disappeared"
  is a scope limit, not a failed save.
- Without `comments:read`, `list_comments` shows approved comments only.
- A `:write` scope implies the `:read` scope of the same resource. `tokens:write` is never in a
  preset: an agent does not mint tokens.
- Calling a tool outside the token's scopes is a tool error `forbidden` with the missing `scope`.
  Tell the owner which scope is needed instead of retrying.

### Images

`upload_media` takes `data` (base64 or a `data:` URL) and optional `filename` and `alt`: PNG, JPEG
or WebP, at most 5 MB (a request is at most 10 MiB). It answers the public `/media/...` URL and a
Markdown snippet. Put the URL in the content as `![alt](/media/...)` or in
`metadata.cover_image` (kinds that declare it). `list_media` (`q` matches file name or alt) finds
an existing image. `delete_media` removes a file and its row; links to it in entries stay, so
update those entries first.

### Content types, single settings, restore

- `list_content_types` / `get_content_type` (`types:read`) show the runtime content types and their
  fields; their records are entries of `kind` = the type's slug, fields in
  `metadata["field:<name>"]`. `create_content_type`, `update_content_type` (`fields` replaces the
  whole list) and `delete_content_type` (deletes its records too) need `types:write`, which only the
  `editor` preset has.
- `get_setting` / `set_setting` read and write one settings key (`{key, value, version}`).
- `restore_revision` puts an entry back to a revision's snapshot as a new version; a deleted entry
  is re-created with its id.

### Terms, comments, menu, settings, dictionary

- Terms belong to `post`: one category and many tags, `terms: [{taxonomy: "category"|"tag",
  term_id}]`. Sending `terms` replaces the whole list. `create_term` takes `{term: {taxonomy_id,
  name, slug?, description?}}`.
- `create_comment` adds a comment as the site owner: approved at once, 2 to 2000 characters,
  `author_name` defaults to the site name. Public visitors' comments wait for moderation
  (`update_comment` sets `status` approved, hold or spam, or `content`).
- `update_menu` sets the primary menu: `{menu: {items: [{target: {kind: "page", id}}]}}` in order.
  A page left out drops out of the menu. Header links that are part of the layout are code.
- `update_settings` sets `description`. The title is the server's site name; another title is
  refused.
- `get_dictionary` answers the site's interface strings (navigation, buttons, form labels) for its
  locale. It is read only: UI copy is edited in the site's code. A site that keeps its strings in
  templates answers an empty `messages`.

### Site variables (`[[name]]`)

A text may hold `[[NAME]]` macros (contacts, legal dates, requisites) whose values live in the project's
`macros.json`. Never type a value for one yourself: the owner fills them in Studio (Project settings > Site variables),
which applies them to files and records. From a shell use `cmd/macros` ([docs/macros.md](docs/macros.md)). A
published site has none left: Publish refuses while one remains.

### Errors

A refusal is a tool result with `isError: true` and `{error, message, scope?, field?}`:
`forbidden` (scope), `not_found` (no record, or the token cannot see it), `invalid` (a field; read
`field` and `message`, fix the value), `conflict` (strict mode), `error` (the site failed; report
it, do not loop).

### A skill for one site

This file is generic. For one site, generate a site skill from its live `manifest` (kinds, public
URL patterns, fields and metadata keys) instead of writing it by hand:

```sh
MCP_BASE_URL=https://<site> MCP_TOKEN=<a read token from the environment> \
  bun scripts/site-skill.ts > SKILL.md
```

## Part 2: changing this repository

### Layout

| Path | What it is |
| --- | --- |
| `contract/tools.json` | The contract: server info, scopes, presets, tools (single source of truth) |
| `contract/contract.schema.json` | JSON Schema of the contract |
| `contract/contract.go` | Go package `github.com/buildytech/mcp/contract` (embeds tools.json; presets, `Grants`) |
| `go/` | Go package `github.com/buildytech/mcp/go` (import as `mcp`): transport, scope check, tool list |
| `rust/` | Rust crate `buildy-mcp` (lib `buildy_mcp`): the same for Rust sites |
| `docs/mcp-tools.md` | Generated reference (never edit by hand) |
| `macros/`, `cmd/macros` | Site variables: `[[name]]` macros, `macros.json`, registry, fill, re-apply ([docs/macros.md](docs/macros.md)); not part of the contract |
| `scripts/` | `check-contract.ts`, `gen-docs.ts` (docs + the roadmap above), `site-skill.ts`, `compat-table.ts` |
| `conformance/` | Black-box HTTP suite against a running site (`run.ts`, `suite.ts`); `site.sh` builds a starter, runs it on PostgreSQL, mints tokens and runs the suite |
| `.github/workflows/` | `ci.yml` (contract, docs, Go, Rust, suite tests), `compat.yml` (starters x contract) |

### Commands

```sh
bun install --frozen-lockfile
bun run verify                 # contract schema + rules, docs up to date, suite unit tests
bun run docs                   # regenerate docs/mcp-tools.md and the roadmap in SKILL.md
go test ./...                  # contract + Go transport
(cd rust && cargo test && cargo clippy --all-targets -- -D warnings)
MCP_BASE_URL=... MCP_TOKEN_EDITOR=... MCP_TOKEN_RECOMMENDED=... [MCP_TOKEN_READ=...] \
  bun run conformance          # against a running managed site; tokens from the environment only
```

### Add or change a tool

1. Contract first: edit `contract/tools.json` (name, title, task, description, scope,
   `recommended`, `inputSchema`). `recommended` must equal what the recommended preset grants;
   `bun run contract:check` enforces it.
2. `bun run docs`, commit the generated files.
3. Implement the handler in both starters (Go: `internal/managed/mcp.go` handlers map; Rust:
   `crates/managed/src/mcp.rs` `run_tool` and `HANDLED`). The Go `mcp.New` and the Rust
   `check_handlers` test refuse a missing or an unknown handler.
4. Extend `conformance/suite.ts` when the tool has behavior worth checking, then run the suite
   against both starters (the `compat` workflow does it on every push).
5. Never rename a tool, drop an argument or narrow a scope in a minor release: tokens and agents
   in use depend on them.

### Releases

- The contract `version` equals the tag without the `v` and `rust/Cargo.toml`'s version.
- Tag `vX.Y.Z` on `main` after CI is green; never move or overwrite a published tag.
- Starters pin a tag: Go `require github.com/buildytech/mcp vX.Y.Z`, Rust
  `buildy-mcp = { git = "https://github.com/buildytech/mcp", tag = "vX.Y.Z" }`.
- Commits go to `main` (no PRs, no force pushes). No secrets, tokens or personal data in the repo
  or in CI logs.
