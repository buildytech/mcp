// Writes docs/mcp-tools.md and the roadmap block of SKILL.md from contract/tools.json. `--check` fails when the committed file differs
// (CI runs it), so the page never drifts from the contract. Never edit docs/mcp-tools.md by hand.
import { readFileSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import { ROOT, loadContract, toolsFor, type Contract, type Tool } from "./contract"

const OUT = join(ROOT, "docs", "mcp-tools.md")
const SKILL = join(ROOT, "SKILL.md")
const START = "<!-- roadmap:start (generated from contract/tools.json by scripts/gen-docs.ts) -->"
const END = "<!-- roadmap:end -->"

/** The SKILL.md roadmap: task, tool, scope, recommended. */
export function roadmap(c: Contract): string {
  const lines = [START, "", "| Task | Tool | Scope | Recommended |", "| --- | --- | --- | --- |"]
  for (const t of c.tools) lines.push(`| ${cell(t.task)} | \`${t.name}\` | ${scopeOf(t)} | ${t.recommended ? "yes" : ""} |`)
  lines.push("", END)
  return lines.join("\n")
}

/** SKILL.md with its roadmap block replaced. */
export function withRoadmap(skill: string, c: Contract): string {
  const a = skill.indexOf(START)
  const b = skill.indexOf(END)
  if (a < 0 || b < a) throw new Error("SKILL.md has no roadmap markers")
  return skill.slice(0, a) + roadmap(c) + skill.slice(b + END.length)
}

const cell = (s: string) => s.replaceAll("|", "\\|").replaceAll("\n", " ")
const scopeOf = (t: Tool) => (t.scope === "" ? "any token" : "`" + t.scope + "`")

interface Prop {
  type?: string
  description?: string
}

function params(t: Tool): string[] {
  const props = (t.inputSchema.properties ?? {}) as Record<string, Prop>
  const required = new Set((t.inputSchema.required ?? []) as string[])
  const names = Object.keys(props)
  if (names.length === 0) return ["No arguments."]
  const lines = ["| Argument | Type | Required | Description |", "| --- | --- | --- | --- |"]
  for (const n of names) {
    const p = props[n]!
    lines.push(`| \`${n}\` | ${p.type ?? "any"} | ${required.has(n) ? "yes" : "no"} | ${cell(p.description ?? "")} |`)
  }
  return lines
}

export function render(c: Contract): string {
  const rec = c.tools.filter((t) => t.recommended)
  const out: string[] = [
    "<!-- Generated from contract/tools.json by scripts/gen-docs.ts (bun run docs). Do not edit by hand. -->",
    "",
    "# BuildY site MCP tools",
    "",
    `Contract version **${c.version}**: ${c.tools.length} tools, ${rec.length} of them in the recommended preset.`,
    "",
    `A BuildY managed site serves them at \`${c.server.path}\` on its own origin (streamable HTTP, stateless: one`,
    "JSON-RPC message or a batch per POST, answered as `application/json`; GET and DELETE are 405). Every request",
    "carries a site API token: `Authorization: Bearer bty_...`. Without a valid token the answer is 401. `tools/list`",
    "shows only the tools the token's scopes allow; calling a tool without its scope is a tool error `forbidden`.",
    "The same records are on the REST API under `/api/v1` (OpenAPI: `/api/v1/openapi.json`).",
    "",
    `Protocol versions: ${c.server.protocolVersions.map((v) => "`" + v + "`").join(", ")}. Largest request: ${c.server.maxBodyBytes / (1 << 20)} MiB.`,
    "",
    "## Presets",
    "",
    "A host (BuildY Studio, the desktop app) offers these scope sets when it issues a token. The recommended one is",
    "selected by default.",
    "",
    "| Preset | Default | Scopes | Tools | What it is for |",
    "| --- | --- | --- | --- | --- |",
  ]
  for (const p of c.presets) {
    out.push(
      `| ${p.title} (\`${p.id}\`) | ${p.default ? "yes" : ""} | ${p.scopes.map((s) => "`" + s + "`").join(", ")} | ${toolsFor(c, p.scopes).length} | ${cell(p.description)} |`,
    )
  }
  out.push(
    "",
    "## Scopes",
    "",
    "A `:write` scope implies the `:read` scope of the same resource. Tools with no scope work with any valid token.",
    "",
    "| Scope | Meaning |",
    "| --- | --- |",
  )
  for (const s of c.scopes) out.push(`| \`${s.name}\` | ${cell(s.description)} |`)
  out.push("", "## Tools", "", "| Tool | Use it to | Scope | Recommended |", "| --- | --- | --- | --- |")
  for (const t of c.tools) out.push(`| [\`${t.name}\`](#${t.name}) | ${cell(t.task)} | ${scopeOf(t)} | ${t.recommended ? "yes" : ""} |`)
  for (const t of c.tools) {
    out.push("", `### ${t.name}`, "", `**${t.title}.** ${t.description}`, "", `Scope: ${scopeOf(t)}. Recommended preset: ${t.recommended ? "yes" : "no"}.`, "")
    out.push(...params(t))
  }
  out.push(
    "",
    "## Results and errors",
    "",
    "A result is `structuredContent` (a JSON object; a list is wrapped as `{\"data\": [...]}`) plus the same JSON as",
    "text. A refusal is a tool result with `isError: true` and a body `{error, message, scope?}`: `forbidden` (the token",
    "lacks the scope), `not_found` (no such record, or the token cannot see it), `invalid` and `conflict` from the",
    "site's checks, `error` for anything else.",
    "",
  )
  return out.join("\n")
}

if (import.meta.main) {
  const c = loadContract()
  const files: [string, string][] = [[OUT, render(c)], [SKILL, withRoadmap(readFileSync(SKILL, "utf8"), c)]]
  if (process.argv.includes("--check")) {
    let stale = false
    for (const [path, text] of files) {
      if (readFileSync(path, "utf8") !== text) {
        console.error(`FAIL ${path.slice(ROOT.length + 1)} is out of date: run \`bun run docs\` and commit it`)
        stale = true
      }
    }
    if (stale) process.exit(1)
    console.log("ok   docs/mcp-tools.md and the SKILL.md roadmap are up to date")
  } else {
    for (const [path, text] of files) writeFileSync(path, text)
    console.log("wrote docs/mcp-tools.md and the SKILL.md roadmap")
  }
}
