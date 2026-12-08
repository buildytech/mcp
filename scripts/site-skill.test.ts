import { expect, test } from "bun:test"
import { renderSkill, urlPattern } from "./site-skill"
import { loadContract, semanticErrors } from "./contract"

test("urlPattern turns the sample's slug into {slug}", () => {
  expect(urlPattern({ slug: "about", id: "1", metadata: { url: { value: "/p/about" } } })).toBe("/p/{slug}")
  expect(urlPattern({ slug: "", id: "01X", metadata: { url: { value: "/c/faq/01X" } } })).toBe("/c/faq/{slug}")
  expect(urlPattern({})).toBeUndefined()
})

test("renderSkill lists kinds, URLs and metadata keys, in English only", () => {
  const md = renderSkill(
    {
      name: "Demo Site",
      locale: "en",
      tools: ["manifest", "list_entries"],
      kinds: [
        { id: "service", label: "Services", url: "/services/{slug}", count: 3, taxonomies: [], fields: [{ id: "title", required: true }], metadata: [{ id: "action_href", type: "href" }] },
        { id: "post", label: "Posts", count: 0, taxonomies: ["category", "tag"], fields: [{ id: "title", required: true }], metadata: [] },
      ],
    },
    "0.1.0",
  )
  expect(md).toContain("name: demo-site-site-mcp")
  expect(md).toContain("| `service` | Services | `/services/{slug}` | 3 | `title`* | `action_href` (href) |")
  expect(md).toContain("`post` takes `category` and `tag` terms.")
  expect(md).not.toMatch(/[\u0400-\u04FF]/)
})

test("the committed contract passes the rules", () => {
  expect(semanticErrors(loadContract())).toEqual([])
})
