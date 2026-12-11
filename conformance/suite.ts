// The conformance suite: black-box HTTP checks of a running BuildY managed site against the
// contract. It needs nothing but the site's origin and tokens; it never prints a token.
import { isDeepStrictEqual } from "node:util"
import { grants, preset, toolsFor, type Contract, type Tool } from "../scripts/contract"

export interface Config {
  /** The site origin, e.g. http://127.0.0.1:18760 or https://<id>.preview.example.org. */
  baseUrl: string
  /** A token with the editor preset (every content tool). */
  editorToken: string
  /** A token with the recommended preset. */
  recommendedToken: string
  /** Optional: a token with the read preset. */
  readToken?: string
  /** Skip the write round trip (create, update, revisions, delete a throwaway entry). */
  readOnly?: boolean
  log?: (line: string) => void
}

export interface Result {
  name: string
  ok: boolean
  detail?: string
}

export interface Report {
  contractVersion: string
  baseUrl: string
  passed: number
  failed: number
  results: Result[]
}

type Json = any

export async function runSuite(c: Contract, cfg: Config): Promise<Report> {
  const base = cfg.baseUrl.replace(/\/+$/, "")
  const url = base + c.server.path
  const log = cfg.log ?? (() => {})
  const results: Result[] = []
  const check = (name: string, ok: boolean, detail?: string) => {
    results.push({ name, ok, detail: ok ? undefined : detail })
    log(`${ok ? "ok  " : "FAIL"} ${name}${!ok && detail ? ": " + detail : ""}`)
  }
  const attempt = async (name: string, fn: () => Promise<void>) => {
    try {
      await fn()
    } catch (e) {
      check(name, false, e instanceof Error ? e.message : String(e))
    }
  }
  let nextId = 1
  const raw = async (body: string, token?: string, extra: Record<string, string> = {}, method = "POST") => {
    const headers: Record<string, string> = { "Content-Type": "application/json", Accept: "application/json, text/event-stream", ...extra }
    if (token !== undefined) headers.Authorization = "Bearer " + token
    const res = await fetch(url, { method, headers, body: method === "POST" ? body : undefined, redirect: "manual" })
    const text = await res.text()
    let json: Json = null
    try {
      json = text ? JSON.parse(text) : null
    } catch {}
    return { status: res.status, json, text }
  }
  const rpc = async (token: string, method: string, params?: Json) => {
    const r = await raw(JSON.stringify({ jsonrpc: "2.0", id: nextId++, method, params }), token)
    if (r.status !== 200 || !r.json) throw new Error(`${method}: HTTP ${r.status} ${r.text.slice(0, 200)}`)
    if (r.json.error) throw new Error(`${method}: JSON-RPC error ${JSON.stringify(r.json.error)}`)
    return r.json.result
  }
  const call = async (token: string, name: string, args: Json = {}) => rpc(token, "tools/call", { name, arguments: args })
  const listNames = async (token: string) => ((await rpc(token, "tools/list")).tools as Json[]).map((t) => t.name as string)
  const errorOf = (r: Json): string | undefined => (r?.isError ? (r.structuredContent?.error ?? "?") : undefined)

  // Transport and authentication.
  await attempt("transport", async () => {
    const init = JSON.stringify({ jsonrpc: "2.0", id: 1, method: "ping" })
    check("POST /mcp without a token is 401", (await raw(init)).status === 401, "got " + (await raw(init)).status)
    const bad = await raw(init, "bty_conformance_not_a_token")
    check("POST /mcp with an unknown token is 401", bad.status === 401, "got " + bad.status)
    const get = await raw("", cfg.editorToken, {}, "GET")
    check("GET /mcp is 405", get.status === 405, "got " + get.status)
    const cross = await raw(init, cfg.editorToken, { Origin: "https://conformance.invalid" })
    check("a cross-origin POST is 403", cross.status === 403, "got " + cross.status)
    const note = await raw(JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" }), cfg.editorToken)
    check("a notification is 202", note.status === 202, "got " + note.status)
    const parse = await raw("{nope", cfg.editorToken)
    // A framework may refuse a body that is not JSON before the transport sees it (HTTP 400).
    check("a malformed body is refused (JSON-RPC -32700 or HTTP 400)", parse.json?.error?.code === -32700 || parse.status === 400, `HTTP ${parse.status} ${parse.text.slice(0, 200)}`)
    const batch = await raw(
      JSON.stringify([{ jsonrpc: "2.0", id: 1, method: "ping" }, { jsonrpc: "2.0", method: "notifications/x" }, { jsonrpc: "2.0", id: 2, method: "ping" }]),
      cfg.editorToken,
    )
    check("a batch answers each request", Array.isArray(batch.json) && batch.json.length === 2, batch.text.slice(0, 200))
    const unknown = await raw(JSON.stringify({ jsonrpc: "2.0", id: 3, method: "resources/list" }), cfg.editorToken)
    check("an unknown method is JSON-RPC -32601", unknown.json?.error?.code === -32601, unknown.text.slice(0, 200))
  })

  await attempt("initialize", async () => {
    const want = c.server.protocolVersions[1] ?? c.server.protocolVersions[0]!
    const r = await rpc(cfg.editorToken, "initialize", { protocolVersion: want, capabilities: {}, clientInfo: { name: "buildy-mcp-conformance", version: c.version } })
    check("initialize echoes a supported protocol version", r.protocolVersion === want, "got " + r.protocolVersion)
    check("initialize names the server", r.serverInfo?.name === c.server.name, "got " + JSON.stringify(r.serverInfo))
    check("initialize has the contract instructions", r.instructions === c.server.instructions, "instructions differ")
    check("initialize offers tools", r.capabilities?.tools !== undefined, JSON.stringify(r.capabilities))
  })

  // tools/list equals the contract.
  await attempt("tools/list", async () => {
    const res = await rpc(cfg.editorToken, "tools/list")
    const listed = res.tools as Json[]
    const editor = preset(c, "editor")
    const want = toolsFor(c, editor.scopes)
    check(
      "tools/list (editor) has exactly the contract tools, in order",
      isDeepStrictEqual(listed.map((t) => t.name), want.map((t) => t.name)),
      diff(listed.map((t) => t.name), want.map((t) => t.name)),
    )
    const bad: string[] = []
    for (const t of want) {
      const got = listed.find((x) => x.name === t.name)
      if (!got) continue
      if (got.title !== t.title || got.description !== t.description || !isDeepStrictEqual(got.inputSchema, t.inputSchema)) bad.push(t.name)
    }
    check("every tool's title, description and inputSchema equal the contract", bad.length === 0, "differ: " + bad.join(", "))
    const rec = await listNames(cfg.recommendedToken)
    const recWant = c.tools.filter((t) => t.recommended).map((t) => t.name)
    check("tools/list (recommended) has exactly the recommended tools", isDeepStrictEqual(rec, recWant), diff(rec, recWant))
    if (cfg.readToken) {
      const read = await listNames(cfg.readToken)
      const readWant = toolsFor(c, preset(c, "read").scopes).map((t) => t.name)
      check("tools/list (read) has exactly the read preset's tools", isDeepStrictEqual(read, readWant), diff(read, readWant))
    }
  })

  // Scope enforcement on MCP and REST.
  await attempt("scopes", async () => {
    const rec = preset(c, "recommended").scopes
    const outside = c.tools.find((t) => !grants(rec, t.scope))
    if (outside) {
      const r = await call(cfg.recommendedToken, outside.name, {})
      check(
        `calling ${outside.name} without ${outside.scope} is a forbidden tool error`,
        errorOf(r) === "forbidden" && r.structuredContent?.scope === outside.scope,
        JSON.stringify(r?.structuredContent),
      )
    }
    const put = await fetch(base + "/api/v1/settings", {
      method: "PUT",
      headers: { Authorization: "Bearer " + cfg.recommendedToken, "Content-Type": "application/json" },
      body: "{}",
    })
    check("REST PUT /api/v1/settings without settings:write is 403", put.status === 403, "got " + put.status)
    const anon = await fetch(base + "/api/v1/entries", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" })
    check("REST POST /api/v1/entries without a token is 401", anon.status === 401, "got " + anon.status)
  })

  // Every tool is implemented: a probe call never ends in the generic "error".
  await attempt("probes", async () => {
    const missing = "01CONFORMANCE0000000000000"
    const probes: Record<string, Json> = {
      get_entry: { id: missing },
      update_entry: { id: missing, entry: { title: "x" } },
      delete_entry: { id: missing },
      create_entry: { entry: {} },
      upload_media: { filename: "x.png", data: "bm90IGFuIGltYWdl" },
      get_term: { id: missing },
      create_term: { term: {} },
      update_term: { id: missing, term: { name: "x" } },
      delete_term: { id: missing },
      get_comment: { id: missing },
      update_comment: { id: missing, comment: { status: "hold" } },
      create_comment: { entry_id: missing, content: "conformance" },
      delete_comment: { id: missing },
      get_menu: { id: "primary" },
      update_menu: { id: "conformance-missing", menu: { items: [] } },
      get_revision: { id: missing },
      get_dictionary: {},
      get_content_type: { id: "conformance-missing" },
      create_content_type: { name: "", slug: "", fields: [] },
      update_content_type: { id: "conformance-missing", name: "x" },
      delete_content_type: { id: "conformance-missing" },
      restore_revision: { id: missing },
      delete_media: { id: missing },
      get_setting: { key: "conformance_missing" },
    }
    // Writes that would change a real site: update_settings is checked below, set_setting has no undo.
    const skipped = new Set(["update_settings", "set_setting"])
    const broken: string[] = []
    for (const t of c.tools) {
      if (skipped.has(t.name)) continue
      const r = await call(cfg.editorToken, t.name, probes[t.name] ?? {})
      if (errorOf(r) === "error" || errorOf(r) === "forbidden") broken.push(`${t.name} (${errorOf(r)})`)
    }
    check(`every tool answers (${c.tools.length - skipped.size} probed)`, broken.length === 0, broken.join(", "))
    const s = await call(cfg.editorToken, "get_settings")
    const desc = s?.structuredContent?.description ?? ""
    const u = await call(cfg.editorToken, "update_settings", { settings: { description: desc } })
    check("update_settings writes the same description back", !u?.isError, JSON.stringify(u?.structuredContent))
  })

  // A write round trip on a throwaway entry, with the recommended token.
  if (!cfg.readOnly) {
    await attempt("round trip", async () => {
      const tok = cfg.recommendedToken
      const manifest = (await call(tok, "manifest")).structuredContent
      const kinds = JSON.stringify(manifest)
      const kind = kinds.includes('"post"') ? "post" : "page"
      const title = `Conformance ${new Date().toISOString().replace(/[^0-9]/g, "").slice(0, 14)}`
      const created = await call(tok, "create_entry", { entry: { kind, title, content: "conformance check" } })
      const e = created.structuredContent
      check("create_entry makes a draft at version 1", !created.isError && e?.status === "draft" && e?.version === 1, JSON.stringify(e).slice(0, 300))
      if (created.isError || !e?.id) return
      try {
        const got = (await call(tok, "get_entry", { id: e.id })).structuredContent
        check("get_entry reads it back", got?.title === title && got?.content === "conformance check", JSON.stringify(got).slice(0, 300))
        const upd = (await call(tok, "update_entry", { id: e.id, entry: { title: title + " v2" } })).structuredContent
        check("update_entry bumps the version", upd?.version === 2 && upd?.title === title + " v2", JSON.stringify(upd).slice(0, 300))
        const revs = (await call(tok, "list_revisions", { entry_id: e.id })).structuredContent
        check("list_revisions has the saves", Array.isArray(revs?.data) && revs.data.length >= 1, JSON.stringify(revs).slice(0, 300))
      } finally {
        const del = await call(tok, "delete_entry", { id: e.id })
        check("delete_entry removes it", !del.isError && del.structuredContent?.deleted === e.id, JSON.stringify(del.structuredContent))
        const gone = await call(tok, "get_entry", { id: e.id })
        check("the deleted entry is not found", errorOf(gone) === "not_found", JSON.stringify(gone.structuredContent))
      }
    })
  }

  // The interface strings, comments by the owner and product metadata.
  if (!cfg.readOnly) {
    await attempt("dictionary", async () => {
      const d = (await call(cfg.recommendedToken, "get_dictionary")).structuredContent
      // The interface strings of resources/lang; a site that keeps its strings in templates has none.
      const n = Object.keys(d?.messages ?? {}).length
      check("get_dictionary answers {locale, messages}", typeof d?.locale === "string" && typeof d?.messages === "object" && d.messages !== null, JSON.stringify(d).slice(0, 200))
      log(`info get_dictionary: ${n} interface strings`)
    })
    await attempt("comments", async () => {
      const tok = cfg.editorToken
      const list = (await call(tok, "list_entries", { kind: "post", per_page: 1 })).structuredContent
      const post = list?.data?.[0]
      if (!post) return log("skip create_comment: the site has no post")
      const r = await call(tok, "create_comment", { entry_id: post.id, content: "  Conformance comment  " })
      const cm = r.structuredContent
      check("create_comment adds an approved, trimmed comment", !r.isError && cm?.status === "approved" && cm?.content === "Conformance comment" && cm?.entry_id === post.id, JSON.stringify(cm).slice(0, 300))
      const short = await call(tok, "create_comment", { entry_id: post.id, content: "x" })
      check("create_comment refuses a one-character text", errorOf(short) === "invalid", JSON.stringify(short.structuredContent))
      if (cm?.id) {
        const del = await call(tok, "delete_comment", { id: cm.id })
        check("delete_comment removes it", !del.isError, JSON.stringify(del.structuredContent))
      }
    })
    await attempt("service metadata", async () => {
      const tok = cfg.recommendedToken
      const manifest = (await call(tok, "manifest")).structuredContent
      const service = (manifest?.resources ?? []).find((r: Json) => r.record?.id === "service")
      // Writable metadata keys are manifest fields with namespace "metadata".
      const keys = (service?.record?.fields ?? []).filter((f: Json) => f.namespace === "metadata").map((f: Json) => f.id)
      if (!service) return log("skip service metadata: the site has no service kind")
      const want = ["stage", "action_label", "action_href", "secondary_action_label", "secondary_action_href"]
      check("the manifest declares the service action metadata", want.every((k) => keys.includes(k)), "declared: " + keys.join(", "))
      const meta = { stage: { value: "Beta" }, action_label: { value: "Try it" }, action_href: { value: "/contact" }, secondary_action_href: { value: "https://example.com/docs" } }
      const r = await call(tok, "create_entry", { entry: { kind: "service", title: "Conformance service", metadata: meta } })
      const e = r.structuredContent
      check("create_entry stores service action metadata", !r.isError && e?.metadata?.action_href?.value === "/contact" && e?.metadata?.stage?.value === "Beta", JSON.stringify(e).slice(0, 300))
      if (!e?.id) return
      try {
        for (const bad of ["javascript:alert(1)", "//evil.example", "ftp://example.com"]) {
          const u = await call(tok, "update_entry", { id: e.id, entry: { metadata: { action_href: { value: bad } } } })
          check(`an action link ${bad} is refused`, errorOf(u) === "invalid", JSON.stringify(u.structuredContent))
        }
      } finally {
        await call(tok, "delete_entry", { id: e.id })
      }
    })
  }

  const failed = results.filter((r) => !r.ok).length
  return { contractVersion: c.version, baseUrl: base, passed: results.length - failed, failed, results }
}

function diff(got: string[], want: string[]): string {
  const extra = got.filter((n) => !want.includes(n))
  const missing = want.filter((n) => !got.includes(n))
  return `extra [${extra.join(", ")}], missing [${missing.join(", ")}]${!extra.length && !missing.length ? " (order differs)" : ""}`
}

export type { Tool }
