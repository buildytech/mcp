# Site variables: `[[name]]` macros

Package `github.com/buildytech/mcp/macros` and the command `cmd/macros` find and fill `[[name]]` inserts in a
site's text: contacts, legal dates, bank requisites, links that are not known when the texts are written. They are
plain data; a starter needs no code for them. BuildY Studio uses the package for Project settings > Site variables
(registry, apply, the publish gate); the command does the same from a shell or CI.

## Syntax

| Written | Means |
| --- | --- |
| `[[NAME]]` | a macro; replaced by the value of `NAME` |
| `[[NAME\|default]]` | the same, with a default used when there is no value |
| `\[[` | a literal `[[` (never a macro) |

A name starts with a letter or `_` and goes on with letters, digits, `_`, `-` and `.`; any script, case sensitive.
Anything else after `[[` (a space, a comma, a bracket, an empty name) is not a macro, so shell tests (`[[ -f x ]]`),
Go types (`[[]string]`) and nested array literals are left alone. A default runs to the first `]]` on the same line.

## Values: `macros.json` in the project root

```json
{
  "macros": {
    "PUBLIC_PHONE": { "value": "+1 555 0100", "source": "owner, Studio", "type": "phone" },
    "BANK": { "needs": "bank name of the settlement account" },
    "SLOGAN": "Plain string form"
  },
  "applied": {
    "PUBLIC_PHONE": { "value": "+1 555 0100", "at": "2026-12-09T01:00:00Z", "places": { "content/terms.md": 2 } }
  }
}
```

- `value` (optional): the text to insert; `source`: where it comes from; `needs`: what is missing (a known gap).
- `type` (optional, else inferred from the name and the context): `text`, `multiline`, `email`, `phone`, `url`,
  `date` (DD.MM.YYYY or YYYY-MM-DD). `group` (optional, else inferred): `contacts`, `legal`, `requisites`, `seo`,
  `other`.
- `applied` is written by the apply step: the value that was inserted and how many times per place, so a changed value
  can be written again (see Re-apply). Keys stay in the file after they are applied.

## Rules

- **Single pass, idempotent.** A value (or a default) that contains `[[` is refused, so filling never makes a new
  macro and a second run changes nothing. Escapes stay escaped until the final pass (`-final`), which turns `\[[`
  into `[[`; run it once, last.
- **Context-correct escaping** by file type: Markdown and text verbatim; `.html`, `.gohtml`, `.tmpl`, `.xml` HTML
  escaped; `.json` as a JSON string body; `.go` and `.rs` as a quoted string body.
- **Context kinds** of each use (`Classify`): `text`, `html-attr`, `meta` (head tags, front matter), `url` (link
  targets), `json`, `code`, plus a block hint (`table-cell`, `heading`, `list-item`, `front-matter`, `paragraph`).
- **Re-apply.** After apply, the text holds the value, not the macro. A changed value is written again only where the
  old value still stands exactly as many times as recorded (`Reapply`); a place edited since is reported and left for
  a hand edit. A value short enough to occur by chance elsewhere in the same file is caught by the count check, not
  prevented: prefer applying once the values are final, and revert with git when in doubt.

## Command

```sh
go run github.com/buildytech/mcp/cmd/macros@main list   -json ./site
go run github.com/buildytech/mcp/cmd/macros@main report -values macros.json -format md ./site
go run github.com/buildytech/mcp/cmd/macros@main fill   -values macros.json -require-source -write ./site
go run github.com/buildytech/mcp/cmd/macros@main fill   -values macros.json -final -out ../copy ./site
go run github.com/buildytech/mcp/cmd/macros@main check  ./site     # exit 1 while a macro is left (a CI gate)
MCP_TOKEN=... go run github.com/buildytech/mcp/cmd/macros@main remote report -url https://site/mcp -values macros.json
```

`fill` is a dry run until `-write` or `-out`. `-require-source` inserts only values that name a source. `remote`
reads a running managed site through its MCP tools (`list_entries`, `get_entry`, `get_settings`, `get_dictionary`)
and `remote fill -apply` saves with `update_entry` / `update_settings` (each save is a revision on the site; the
dictionary is read only and only reported). The token comes from the environment (`-token-env`, default
`MCP_TOKEN`) and is never printed.

## Why no MCP tool

The registry needs the project's files and its `macros.json`, which the site does not see; the database side is
already covered by the site's entry tools. So the contract has no `list_placeholders` / `fill_placeholders`: an agent
uses `remote` (or the entry tools directly), and BuildY Studio runs the registry on the host.
