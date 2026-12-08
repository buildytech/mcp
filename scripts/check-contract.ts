// Validates contract/tools.json against contract/contract.schema.json (JSON Schema 2020-12), checks
// the rules the schema cannot express, and that the version equals the Rust crate's version.
import Ajv2020 from "ajv/dist/2020"
import { readFileSync } from "node:fs"
import { join } from "node:path"
import { CONTRACT_PATH, ROOT, loadContract, semanticErrors } from "./contract"

const schema = JSON.parse(readFileSync(join(ROOT, "contract", "contract.schema.json"), "utf8"))
const doc = JSON.parse(readFileSync(CONTRACT_PATH, "utf8"))
const ajv = new Ajv2020({ allErrors: true, strict: true })
const validate = ajv.compile(schema)
const errs: string[] = []
if (!validate(doc)) for (const e of validate.errors ?? []) errs.push(`${e.instancePath || "/"} ${e.message}`)
const c = loadContract()
errs.push(...semanticErrors(c))
const cargo = readFileSync(join(ROOT, "rust", "Cargo.toml"), "utf8").match(/^version = "([^"]+)"/m)?.[1]
if (cargo !== c.version) errs.push(`contract version ${c.version} differs from rust/Cargo.toml version ${cargo}`)
if (errs.length) {
  for (const e of errs) console.error("FAIL " + e)
  process.exit(1)
}
console.log(`ok   contract ${c.version}: ${c.tools.length} tools, ${c.tools.filter((t) => t.recommended).length} recommended, ${c.scopes.length} scopes, presets ${c.presets.map((p) => p.id).join(", ")}`)
