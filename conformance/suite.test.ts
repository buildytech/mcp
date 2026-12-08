// The suite against an in-process fake site that follows the contract: every check passes, and a
// site that drifts (an extra tool) fails.
import { expect, test } from "bun:test"
import { grants, loadContract, preset } from "../scripts/contract"
import { runSuite } from "./suite"

const c = loadContract()
const tokens: Record<string, string[]> = {
  ed: preset(c, "editor").scopes,
  rec: preset(c, "recommended").scopes,
  read: preset(c, "read").scopes,
}

function fakeSite(extraTool = false) {
  const entries = new Map<string, any>()
  let n = 0
  const ok = (v: any) => ({ content: [{ type: "text", text: JSON.stringify(v) }], structuredContent: v })
  const fail = (error: string, extra: any = {}) => ({ isError: true, content: [{ type: "text", text: error }], structuredContent: { error, message: error, ...extra } })
  const run = (scopes: string[], name: string, a: any) => {
    const t = c.tools.find((x) => x.name === name)!
    if (!grants(scopes, t.scope)) return fail("forbidden", { scope: t.scope })
    switch (name) {
      case "manifest":
        return ok({ resources: [{ kind: "post" }] })
      case "create_entry":
        if (!a.entry?.title) return fail("invalid")
        const e = { id: "e" + ++n, status: "draft", version: 1, ...a.entry }
        entries.set(e.id, e)
        return ok(e)
      case "get_entry":
        return entries.has(a.id) ? ok(entries.get(a.id)) : fail("not_found")
      case "update_entry": {
        const cur = entries.get(a.id)
        if (!cur) return fail("not_found")
        Object.assign(cur, a.entry, { version: cur.version + 1 })
        return ok(cur)
      }
      case "delete_entry":
        return entries.delete(a.id) ? ok({ deleted: a.id }) : fail("not_found")
      case "list_revisions":
        return ok({ data: [{ id: "r1" }], page: 1, per_page: 50, total: 1 })
      case "get_dictionary":
        return ok({ locale: "en", messages: { "nav.home": "Home" } })
      case "get_settings":
        return ok({ id: "site", description: "d" })
      default:
        return a.id ? fail("not_found") : ok({ data: [] })
    }
  }
  return Bun.serve({
    port: 0,
    async fetch(req) {
      const auth = req.headers.get("authorization")
      const scopes = auth ? tokens[auth.replace("Bearer ", "")] : undefined
      const u = new URL(req.url)
      if (u.pathname === "/api/v1/settings" || u.pathname === "/api/v1/entries") {
        if (!scopes) return new Response("{}", { status: 401 })
        return new Response("{}", { status: grants(scopes, "settings:write") ? 200 : 403 })
      }
      if (!scopes) return new Response("{}", { status: 401 })
      if (req.method !== "POST") return new Response("{}", { status: 405 })
      if (req.headers.get("origin")) return new Response("{}", { status: 403 })
      let body: any
      try {
        body = JSON.parse(await req.text())
      } catch {
        return Response.json({ jsonrpc: "2.0", id: null, error: { code: -32700, message: "parse error" } })
      }
      const one = (m: any) => {
        if (m.id === undefined) return undefined
        const r = (result: any) => ({ jsonrpc: "2.0", id: m.id, result })
        switch (m.method) {
          case "ping":
            return r({})
          case "initialize":
            return r({ protocolVersion: m.params.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: c.server.name }, instructions: c.server.instructions })
          case "tools/list": {
            const list = c.tools.filter((t) => grants(scopes, t.scope)).map(({ name, title, description, inputSchema }) => ({ name, title, description, inputSchema }))
            if (extraTool) list.push({ name: "extra", title: "x", description: "x", inputSchema: { type: "object" } })
            return r({ tools: list })
          }
          case "tools/call":
            return r(run(scopes, m.params.name, m.params.arguments ?? {}))
          default:
            return { jsonrpc: "2.0", id: m.id, error: { code: -32601, message: "method not found" } }
        }
      }
      if (Array.isArray(body)) return Response.json(body.map(one).filter(Boolean))
      const out = one(body)
      return out ? Response.json(out) : new Response(null, { status: 202 })
    },
  })
}

test("a site that follows the contract passes", async () => {
  const s = fakeSite()
  try {
    const r = await runSuite(c, { baseUrl: s.url.origin, editorToken: "ed", recommendedToken: "rec", readToken: "read" })
    expect(r.results.filter((x) => !x.ok)).toEqual([])
    expect(r.passed).toBeGreaterThan(20)
  } finally {
    s.stop(true)
  }
})

test("a site with a tool outside the contract fails", async () => {
  const s = fakeSite(true)
  try {
    const r = await runSuite(c, { baseUrl: s.url.origin, editorToken: "ed", recommendedToken: "rec", readOnly: true })
    expect(r.failed).toBeGreaterThan(0)
    expect(r.results.find((x) => !x.ok)?.name).toContain("tools/list")
  } finally {
    s.stop(true)
  }
})
