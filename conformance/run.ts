// Runs the conformance suite against a running site.
//
//   MCP_BASE_URL=http://127.0.0.1:18760 MCP_TOKEN_EDITOR=... MCP_TOKEN_RECOMMENDED=... \
//     [MCP_TOKEN_READ=...] [MCP_READ_ONLY=1] [MCP_REPORT=report.json] bun conformance/run.ts
//
// Tokens come from the environment only and are never printed. Exit 1 when a check fails.
import { writeFileSync } from "node:fs"
import { loadContract } from "../scripts/contract"
import { runSuite } from "./suite"

const env = (k: string) => process.env[k]?.trim() || undefined
const baseUrl = env("MCP_BASE_URL")
const editorToken = env("MCP_TOKEN_EDITOR")
const recommendedToken = env("MCP_TOKEN_RECOMMENDED")
if (!baseUrl || !editorToken || !recommendedToken) {
  console.error("set MCP_BASE_URL, MCP_TOKEN_EDITOR and MCP_TOKEN_RECOMMENDED (MCP_TOKEN_READ optional)")
  process.exit(2)
}
const c = loadContract()
console.log(`conformance: contract ${c.version} against ${baseUrl}`)
const report = await runSuite(c, {
  baseUrl,
  editorToken,
  recommendedToken,
  readToken: env("MCP_TOKEN_READ"),
  readOnly: env("MCP_READ_ONLY") === "1",
  log: (l) => console.log(l),
})
console.log(`${report.passed} passed, ${report.failed} failed`)
const out = env("MCP_REPORT")
// MCP_REPORT_META: what was tested (starter, commit, pinned mcp version, preset), for the compat table.
if (out) writeFileSync(out, JSON.stringify({ ...report, meta: JSON.parse(env("MCP_REPORT_META") ?? "{}") }, null, 2) + "\n")
process.exit(report.failed ? 1 : 0)
