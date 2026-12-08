// The compatibility table (starter x contract) from the conformance reports of the compat workflow:
//   bun scripts/compat-table.ts <reports-dir>   -> Markdown on stdout
import { readdirSync, readFileSync } from "node:fs"
import { join } from "node:path"

interface Row {
  starter: string
  commit: string
  pinned: string
  preset: string
  contract: string
  passed: number
  failed: number
  failures: string[]
}

export function table(rows: Row[]): string {
  const out = [
    "## BuildY MCP compatibility",
    "",
    "| Starter | Commit | Pinned buildytech/mcp | Tested contract | Preset | Result |",
    "| --- | --- | --- | --- | --- | --- |",
  ]
  for (const r of rows.sort((a, b) => (a.starter + a.preset).localeCompare(b.starter + b.preset))) {
    const result = r.failed ? `FAIL (${r.failed} of ${r.passed + r.failed}): ${r.failures.join("; ")}` : `pass (${r.passed} checks)`
    out.push(`| ${r.starter} | \`${r.commit.slice(0, 7)}\` | ${r.pinned || "none"} | ${r.contract} | ${r.preset} | ${result} |`)
  }
  return out.join("\n") + "\n"
}

if (import.meta.main) {
  const dir = process.argv[2]
  if (!dir) {
    console.error("usage: bun scripts/compat-table.ts <reports-dir>")
    process.exit(2)
  }
  const rows: Row[] = []
  const walk = (d: string) => {
    for (const e of readdirSync(d, { withFileTypes: true })) {
      const p = join(d, e.name)
      if (e.isDirectory()) walk(p)
      else if (e.name.endsWith(".json")) {
        const r = JSON.parse(readFileSync(p, "utf8"))
        rows.push({
          starter: r.meta?.starter ?? "?",
          commit: r.meta?.commit ?? "?",
          pinned: r.meta?.pinned ?? "",
          preset: r.meta?.preset ?? "?",
          contract: r.contractVersion,
          passed: r.passed,
          failed: r.failed,
          failures: (r.results ?? []).filter((x: { ok: boolean }) => !x.ok).map((x: { name: string }) => x.name),
        })
      }
    }
  }
  walk(dir)
  process.stdout.write(table(rows))
}
