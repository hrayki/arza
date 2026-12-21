import { readFileSync } from "node:fs"
import { isDeepStrictEqual } from "node:util"

const file = "apps/web/src/api/openapi.json"
const committed = readFileSync(new URL(`../${file}`, import.meta.url), "utf8")
const served = readFileSync(0, "utf8")

if (committed !== served) {
  const [was, is] = [committed, served].map((s) => JSON.parse(s))
  const parts = (spec) => new Map([...Object.entries(spec.paths), ...Object.entries(spec.components.schemas)])
  const [before, after] = [was, is].map(parts)
  const changed = [...new Set([...before.keys(), ...after.keys()])].filter((k) => !isDeepStrictEqual(before.get(k), after.get(k)))
  console.error(`${file} doesn't match the HTTP handlers. Run pnpm gen:api and commit what it writes.`)
  console.error(changed.length ? `Different: ${changed.join(", ")}` : "Different: something outside the paths and schemas")
  process.exitCode = 1
}
