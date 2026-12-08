// The contract (contract/tools.json) for the scripts and the conformance suite, with the same checks
// as the Go and Rust packages (Check / check).
import { readFileSync } from "node:fs"
import { join } from "node:path"

export interface Tool {
  name: string
  title: string
  task: string
  description: string
  scope: string
  recommended: boolean
  inputSchema: Record<string, unknown>
}
export interface Preset {
  id: string
  title: string
  description: string
  default: boolean
  scopes: string[]
}
export interface Contract {
  version: string
  server: { name: string; path: string; protocolVersions: string[]; maxBodyBytes: number; instructions: string }
  scopes: { name: string; description: string }[]
  presets: Preset[]
  tools: Tool[]
}

export const ROOT = join(import.meta.dir, "..")
export const CONTRACT_PATH = join(ROOT, "contract", "tools.json")

export function loadContract(path = CONTRACT_PATH): Contract {
  return JSON.parse(readFileSync(path, "utf8")) as Contract
}

/** "" is granted to any token; a :write scope grants the :read scope of the same resource. */
export function grants(scopes: string[], scope: string): boolean {
  if (scope === "" || scopes.includes(scope)) return true
  return scope.endsWith(":read") && scopes.includes(scope.slice(0, -":read".length) + ":write")
}

export function preset(c: Contract, id: string): Preset {
  const p = c.presets.find((x) => x.id === id)
  if (!p) throw new Error(`no preset ${id}`)
  return p
}

export function toolsFor(c: Contract, scopes: string[]): Tool[] {
  return c.tools.filter((t) => grants(scopes, t.scope))
}

/** The checks JSON Schema cannot express (the same list as contract.Check in Go). */
export function semanticErrors(c: Contract): string[] {
  const errs: string[] = []
  const known = new Set(c.scopes.map((s) => s.name))
  if (known.size !== c.scopes.length) errs.push("a scope is listed twice")
  const defaults = c.presets.filter((p) => p.default)
  if (defaults.length !== 1 || defaults[0]!.id !== "recommended") errs.push('exactly one default preset, with id "recommended"')
  for (const p of c.presets) {
    for (const s of p.scopes) {
      if (!known.has(s)) errs.push(`preset ${p.id}: unknown scope ${s}`)
      if (s === "tokens:write") errs.push(`preset ${p.id}: tokens:write is never part of a preset`)
    }
  }
  const rec = c.presets.find((p) => p.id === "recommended")?.scopes ?? []
  const names = new Set<string>()
  for (const t of c.tools) {
    if (names.has(t.name)) errs.push(`tool ${t.name} twice`)
    names.add(t.name)
    if (t.scope !== "" && !known.has(t.scope)) errs.push(`tool ${t.name}: unknown scope ${t.scope}`)
    if (t.recommended !== grants(rec, t.scope)) errs.push(`tool ${t.name}: recommended is ${t.recommended}, the preset grants ${!t.recommended}`)
  }
  return errs
}
