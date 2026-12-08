# buildytech/mcp

The site-level MCP server of BuildY managed starters, as one contract shared by every starter:

- [fastygo/laravel-starter](https://github.com/fastygo/laravel-starter) (Go)
- [fastyrusty/starter](https://github.com/fastyrusty/starter) (Rust)

A managed site answers MCP at `POST /mcp` (streamable HTTP, stateless JSON-RPC) with a bearer
token minted in BuildY Studio. Each token carries scopes; `tools/list` shows only the tools those
scopes allow. Studio preselects the **recommended** preset: content editing and uploads plus
read-only access to terms, comments, menus, settings, revisions and the content graph (20 of 28
tools).

| What | Where |
| --- | --- |
| Contract (single source of truth) | [`contract/tools.json`](contract/tools.json), schema [`contract/contract.schema.json`](contract/contract.schema.json) |
| Tool reference (generated) | [`docs/mcp-tools.md`](docs/mcp-tools.md) |
| How agents use the tools, how to change this repo | [`SKILL.md`](SKILL.md) |
| Go packages | `github.com/buildytech/mcp/contract`, `github.com/buildytech/mcp/go` |
| Rust crate | `buildy-mcp` in [`rust/`](rust) |
| Conformance suite | [`conformance/`](conformance) |
| Per-site skill generator | [`scripts/site-skill.ts`](scripts/site-skill.ts) |
| Site variables (`[[name]]` macros): Go package and command | [`macros/`](macros), [`cmd/macros`](cmd/macros), [docs/macros.md](docs/macros.md) |

## Use it in a starter

Go:

```go
import (
	"github.com/buildytech/mcp/contract"
	mcp "github.com/buildytech/mcp/go"
)

srv, err := mcp.New(mcp.Config{Title: "My site", Version: "1.0.0", Handlers: handlers})
reply := srv.Serve(ctx, token, r.Body) // token implements Can(scope string) bool
```

Rust (`Cargo.toml`):

```toml
buildy-mcp = { git = "https://github.com/buildytech/mcp", tag = "v0.1.0" }
```

`buildy_mcp::serve(&handlers, &token, &info, body).await` answers a request; `buildy_mcp::check_handlers`
fails a test when the site misses a tool of the contract.

## Check a running site

```sh
bun install --frozen-lockfile
MCP_BASE_URL=https://<site> MCP_TOKEN_EDITOR=... MCP_TOKEN_RECOMMENDED=... bun run conformance
```

Tokens are read from the environment and never printed. The suite creates and deletes its own
test records; run it against a throwaway site. `conformance/site.sh` builds a starter, runs it on
PostgreSQL with demo content, mints throwaway tokens and runs the suite (used by CI).

## CI

- `ci.yml`: contract schema and rules, generated docs up to date, suite tests, Go and Rust.
- `compat.yml`: on every push, nightly and on demand, both starters at `main` against this
  contract, blog and corporate demo content; the job summary is the compatibility table.

## Security

See [SECURITY.md](SECURITY.md).

## License

MIT, see [LICENSE](LICENSE).
