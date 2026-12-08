<!-- Generated from contract/tools.json by scripts/gen-docs.ts (bun run docs). Do not edit by hand. -->

# BuildY site MCP tools

Contract version **0.1.0**: 28 tools, 20 of them in the recommended preset.

A BuildY managed site serves them at `/mcp` on its own origin (streamable HTTP, stateless: one
JSON-RPC message or a batch per POST, answered as `application/json`; GET and DELETE are 405). Every request
carries a site API token: `Authorization: Bearer bty_...`. Without a valid token the answer is 401. `tools/list`
shows only the tools the token's scopes allow; calling a tool without its scope is a tool error `forbidden`.
The same records are on the REST API under `/api/v1` (OpenAPI: `/api/v1/openapi.json`).

Protocol versions: `2025-06-18`, `2025-03-26`, `2024-11-05`. Largest request: 10 MiB.

## Presets

A host (BuildY Studio, the desktop app) offers these scope sets when it issues a token. The recommended one is
selected by default.

| Preset | Default | Scopes | Tools | What it is for |
| --- | --- | --- | --- | --- |
| Recommended (`recommended`) | yes | `entries:write`, `media:write`, `terms:read`, `comments:read`, `menus:read`, `settings:read`, `revisions:read`, `graph:read` | 20 | A day-to-day content agent: reads everything, writes entries (posts, pages) and uploads images. Site structure (categories and tags, the menu, settings) and comment moderation stay with the owner. |
| Read only (`read`) |  | `entries:read`, `terms:read`, `comments:read`, `menus:read`, `settings:read`, `graph:read`, `revisions:read` | 16 | Reads everything an agent may see, changes nothing. |
| Full editor (`editor`) |  | `entries:write`, `terms:write`, `comments:write`, `menus:write`, `settings:write`, `media:write`, `graph:read`, `revisions:read` | 28 | Every content tool: entries, media, categories and tags, comments, the menu and settings (everything but tokens:write). |

## Scopes

A `:write` scope implies the `:read` scope of the same resource. Tools with no scope work with any valid token.

| Scope | Meaning |
| --- | --- |
| `entries:read` | Read drafts and archived entries and the media list (published entries need no scope). |
| `entries:write` | Create, update and delete entries (implies entries:read). |
| `terms:read` | Read categories and tags (the tools that list them need no scope; reserved for scoped reads). |
| `terms:write` | Create, update and delete categories and tags (implies terms:read). |
| `comments:read` | Read comments in every status: approved, hold, spam (approved ones need no scope). |
| `comments:write` | Moderate, edit and delete comments (implies comments:read). |
| `menus:read` | Read menus (the menu tools need no scope; reserved for scoped reads). |
| `menus:write` | Set the primary menu (implies menus:read). |
| `settings:read` | Read site settings (the settings tool needs no scope; reserved for scoped reads). |
| `settings:write` | Change site settings (implies settings:read). |
| `media:write` | Upload images to the site's media folder. |
| `graph:read` | Read the site graph (routes, records and their links). |
| `revisions:read` | Read entry revisions (one snapshot per save). |
| `tokens:write` | List, issue and revoke API tokens. Never part of a preset: an agent does not mint tokens. |

## Tools

| Tool | Use it to | Scope | Recommended |
| --- | --- | --- | --- |
| [`manifest`](#manifest) | Which kinds exist and which fields and metadata keys each one takes | any token | yes |
| [`list_entries`](#list_entries) | Find records (filter by kind, status, q; never guess an id) | any token | yes |
| [`get_entry`](#get_entry) | Read one record: full Markdown and its version | any token | yes |
| [`create_entry`](#create_entry) | Add a record (a draft unless you set status published) | `entries:write` | yes |
| [`update_entry`](#update_entry) | Change the fields you send; the others stay | `entries:write` | yes |
| [`delete_entry`](#delete_entry) | Remove a record (its last snapshot stays in the revisions) | `entries:write` | yes |
| [`upload_media`](#upload_media) | Add a PNG, JPEG or WebP image | `media:write` | yes |
| [`list_media`](#list_media) | Find an image that is already on the site | `entries:read` | yes |
| [`list_terms`](#list_terms) | Find categories and tags | any token | yes |
| [`get_term`](#get_term) | Read one category or tag | any token | yes |
| [`list_taxonomies`](#list_taxonomies) | See the taxonomies with their terms | any token | yes |
| [`create_term`](#create_term) | Add a category or tag | `terms:write` |  |
| [`update_term`](#update_term) | Rename a category or tag | `terms:write` |  |
| [`delete_term`](#delete_term) | Remove a category or tag | `terms:write` |  |
| [`list_comments`](#list_comments) | Read the comments on a post | any token | yes |
| [`get_comment`](#get_comment) | Read one comment | any token | yes |
| [`create_comment`](#create_comment) | Reply as the site owner (approved at once) | `comments:write` |  |
| [`update_comment`](#update_comment) | Approve, hold, mark spam or edit a comment | `comments:write` |  |
| [`delete_comment`](#delete_comment) | Remove a comment | `comments:write` |  |
| [`list_menus`](#list_menus) | See which pages the primary menu shows | any token | yes |
| [`get_menu`](#get_menu) | Read the primary menu | any token | yes |
| [`update_menu`](#update_menu) | Reorder the primary menu (pages only) | `menus:write` |  |
| [`get_settings`](#get_settings) | Site title, description and language | any token | yes |
| [`update_settings`](#update_settings) | Change the site description | `settings:write` |  |
| [`get_dictionary`](#get_dictionary) | Read the interface strings (read only) | any token | yes |
| [`list_revisions`](#list_revisions) | See who changed a record and when | `revisions:read` | yes |
| [`get_revision`](#get_revision) | Read an old snapshot of a record | `revisions:read` | yes |
| [`get_graph`](#get_graph) | Find orphans, unlinked pages and where a new page fits | `graph:read` | yes |

### manifest

**Site manifest.** The record types this site serves (entry kinds, fields, taxonomies).

Scope: any token. Recommended preset: yes.

No arguments.

### list_entries

**List entries.** Entries (posts, pages, services, cases, content types), newest first. With entries:read: drafts too. Filters: kind, status, q (title).

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `kind` | string | no | post, page, service, case or a content type |
| `page` | integer | no | Page, from 1 |
| `per_page` | integer | no | Records per page, at most 100 (default 50) |
| `q` | string | no | Title contains |
| `status` | string | no | draft, published, archived |

### get_entry

**Get an entry.** One entry with its Markdown content and version.

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Entry id |

### create_entry

**Create an entry.** Create an entry: kind and title are required; content is Markdown (embed images uploaded with upload_media as ![alt](/media/...)). Status defaults to draft.

Scope: `entries:write`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `entry` | object | yes | Contract entry fields to set (https://schema.buildy.tw/entry.schema.json): title, slug, status (draft\|published\|archived for posts), content (Markdown), excerpt, published_at (RFC 3339), pinned, order, terms [{taxonomy: category\|tag, term_id}], metadata {key: {value}} with the keys the manifest declares for the kind (resources[].record.metadata, e.g. cover_image: {value: "/media/..."}). Only the fields you send change. |

### update_entry

**Update an entry.** Change the fields you send (the others stay). The save bumps the version and keeps a revision; the last save wins unless the site enforces versions (then a stale version is a conflict with a diff: read the entry again, merge, retry).

Scope: `entries:write`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `entry` | object | yes | Contract entry fields to set (https://schema.buildy.tw/entry.schema.json): title, slug, status (draft\|published\|archived for posts), content (Markdown), excerpt, published_at (RFC 3339), pinned, order, terms [{taxonomy: category\|tag, term_id}], metadata {key: {value}} with the keys the manifest declares for the kind (resources[].record.metadata, e.g. cover_image: {value: "/media/..."}). Only the fields you send change. |
| `id` | string | yes | Entry id |
| `version` | integer | no | The version you read (checked only when the site enforces versions) |

### delete_entry

**Delete an entry.** Delete an entry (its last snapshot stays in the revisions).

Scope: `entries:write`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Entry id |

### upload_media

**Upload an image.** Store a PNG, JPEG or WebP image (base64, at most 5 MB) in the site's media folder. Answers its public URL and a Markdown snippet to put in an entry's content or metadata.cover_image.

Scope: `media:write`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `alt` | string | no | Alternative text |
| `data` | string | yes | The image bytes, base64 (a data: URL works too) |
| `filename` | string | no | Original file name, e.g. cover.png |

### list_media

**List images.** The uploaded images, newest first (q: file name or alt contains), with their /media/... URL and Markdown snippet.

Scope: `entries:read`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `page` | integer | no | Page, from 1 |
| `per_page` | integer | no | Records per page, at most 100 (default 50) |
| `q` | string | no | File name or alt contains |

### list_terms

**List terms.** Categories and tags (filter: taxonomy = category or tag).

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `page` | integer | no | Page, from 1 |
| `per_page` | integer | no | Records per page, at most 100 (default 50) |
| `taxonomy` | string | no | category or tag |

### get_term

**Get a term.** One category or tag.

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Term id |

### list_taxonomies

**List taxonomies.** The taxonomies with their terms.

Scope: any token. Recommended preset: yes.

No arguments.

### create_term

**Create a term.** Create a category or tag: {taxonomy_id: category|tag, name, slug?, description?}.

Scope: `terms:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `term` | object | yes |  |

### update_term

**Update a term.** Change a term's name, slug or description.

Scope: `terms:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Term id |
| `term` | object | yes |  |

### delete_term

**Delete a term.** Delete a category or tag.

Scope: `terms:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Term id |

### list_comments

**List comments.** Comments (approved; with comments:read every status: hold, spam). Filters: entry_id, status.

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `entry_id` | string | no | Entry id |
| `page` | integer | no | Page, from 1 |
| `per_page` | integer | no | Records per page, at most 100 (default 50) |
| `status` | string | no | approved, hold or spam |

### get_comment

**Get a comment.** One comment.

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Comment id |

### create_comment

**Add a comment.** Add a comment to a post as the site owner: it is approved at once (the public form's comments wait for moderation). Text of 2 to 2000 characters, stored trimmed and shown escaped; author_name defaults to the site name.

Scope: `comments:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `entry_id` | string | yes | The post's id |
| `content` | string | yes | The comment text (plain text, 2 to 2000 characters) |
| `author_name` | string | no | Shown author, at most 80 characters (default: the site name) |

### update_comment

**Moderate a comment.** Set a comment's status (approved, hold, spam) or content.

Scope: `comments:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `comment` | object | yes |  |
| `id` | string | yes | Comment id |

### delete_comment

**Delete a comment.** Delete a comment.

Scope: `comments:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Comment id |

### list_menus

**List menus.** The site's menus (primary: published pages shown in the navigation).

Scope: any token. Recommended preset: yes.

No arguments.

### get_menu

**Get a menu.** One menu (primary).

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | primary |

### update_menu

**Update a menu.** Set the primary menu: {items: [{target: {kind: page, id}}]} in order.

Scope: `menus:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | primary |
| `menu` | object | yes |  |

### get_settings

**Site settings.** Title, description and language.

Scope: any token. Recommended preset: yes.

No arguments.

### update_settings

**Update settings.** Set the site description.

Scope: `settings:write`. Recommended preset: no.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `settings` | object | yes |  |

### get_dictionary

**Dictionary.** The site's interface strings (resources/lang/<locale>.json: navigation, buttons, form labels) for its locale. Read only: UI copy is edited in the site's code, not through the API.

Scope: any token. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `locale` | string | no | BCP 47 tag |

### list_revisions

**List revisions.** Entry snapshots, newest first: one per save from any source (API, MCP, Studio, the built-in agent, the site admin).

Scope: `revisions:read`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `entry_id` | string | no | Entry id |
| `page` | integer | no | Page, from 1 |
| `per_page` | integer | no | Records per page, at most 100 (default 50) |

### get_revision

**Get a revision.** One revision with its entry snapshot.

Scope: `revisions:read`. Recommended preset: yes.

| Argument | Type | Required | Description |
| --- | --- | --- | --- |
| `id` | string | yes | Revision id |

### get_graph

**Site graph.** The site's routes, record types, entries and terms as nodes, and how they connect (parent, type, menu, category, tag, internal link) as edges. Use it to find orphans, pages without links, or where a new article fits.

Scope: `graph:read`. Recommended preset: yes.

No arguments.

## Results and errors

A result is `structuredContent` (a JSON object; a list is wrapped as `{"data": [...]}`) plus the same JSON as
text. A refusal is a tool result with `isError: true` and a body `{error, message, scope?}`: `forbidden` (the token
lacks the scope), `not_found` (no such record, or the token cannot see it), `invalid` and `conflict` from the
site's checks, `error` for anything else.
