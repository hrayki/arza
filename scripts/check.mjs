import { spawn } from "node:child_process"
import path from "node:path"

const root = path.dirname(import.meta.dirname)
const api = path.join(root, "apps/api")
const web = path.join(root, "apps/web")
const android = path.join(root, "apps/android")

const fixApi = "Run pnpm gen:api and commit what it writes."

const groups = {
  repo: {
    format: { in: root, run: `prettier --check "**/*.{js,mjs,ts,tsx,css}"`, fix: "Run pnpm format." },
    lint: { in: root, run: "oxlint" },
    guard: { in: root, run: "node scripts/guard.mjs" },
    versions: { in: root, run: "node scripts/check-versions.mjs" },
    scripts: { in: root, run: "node --test scripts/" },
  },
  server: {
    format: { in: api, run: `files=$(gofmt -l .); [ -z "$files" ] || { echo "$files"; exit 1; }`, fix: "Run pnpm format." },
    build: { in: api, run: "go build ./..." },
    vet: { in: api, run: "go vet ./...", after: "build" },
    staticcheck: { in: api, run: "go tool staticcheck ./...", after: "build" },
    openapi: { in: api, run: `go run ./cmd/arza openapi | node "${root}/scripts/check-openapi.mjs"`, after: "build" },
    test: { in: api, run: "go test -count=1 ./...", after: "build", wait: ["vet", "staticcheck", "openapi"] },
  },
  web: {
    types: { in: web, run: "tsc" },
    design: { in: web, run: "node scripts/check-design.mjs" },
    knip: { in: web, run: "knip" },
    schema: {
      in: root,
      run: "openapi-typescript apps/web/src/api/openapi.json --root-types --root-types-no-schema-prefix -o apps/web/src/api/schema.d.ts --check",
      fix: fixApi,
    },
    test: { in: web, run: "vitest run" },
    build: { in: web, run: `vite build --outDir "${root}/.local/check/web"` },
  },
  android: {
    schema: { in: root, run: "node scripts/gen-kotlin.mjs --check", fix: fixApi },
    icons: { in: root, run: "node scripts/gen-icons.mjs --check", fix: "Run node scripts/gen-icons.mjs and commit what it writes." },
    gradle: { in: android, run: "./gradlew --console=plain ktfmtCheck :app:assembleDebug :app:lintDebug :app:testDebugUnitTest" },
  },
}

function execute({ in: cwd, run }) {
  const output = []
  return new Promise((resolve) => {
    const child = spawn("bash", ["-euo", "pipefail", "-c", run], {
      cwd,
      env: { ...process.env, PATH: `${cwd}/node_modules/.bin:${root}/node_modules/.bin:${process.env.PATH}` },
      stdio: ["ignore", "pipe", "pipe"],
    })
    child.stdout.on("data", (d) => output.push(d))
    child.stderr.on("data", (d) => output.push(d))
    child.on("close", (code) => resolve({ ok: code === 0, output: Buffer.concat(output).toString().trim() }))
  })
}

const seconds = (since) => `${((performance.now() - since) / 1000).toFixed(1)}s`

function start(group) {
  const running = {}
  const begin = async (part) => {
    const { after, wait, fix } = groups[group][part]
    const name = `${group} ${part}`
    if (after && (await running[after]).status !== "ok") {
      console.log(`skipped ${name}, because ${group} ${after} failed`)
      return { name, status: "skipped" }
    }
    if (wait) await Promise.all(wait.map((dep) => running[dep]))
    const started = performance.now()
    const { ok, output } = await execute(groups[group][part])
    if (ok) console.log(`ok      ${name}  ${seconds(started)}`)
    else console.log(["", `FAILED  ${name}  ${seconds(started)}`, output, fix, ""].filter((l) => l !== undefined).join("\n"))
    return { name, status: ok ? "ok" : "failed" }
  }
  for (const part of Object.keys(groups[group])) running[part] = begin(part)
  return Object.values(running)
}

const asked = process.argv.slice(2)
const unknown = asked.filter((g) => !groups[g])
if (unknown.length) {
  console.error(`There is no check called ${unknown.join(" or ")}. There are: ${Object.keys(groups).join(", ")}.`)
  process.exit(2)
}

const started = performance.now()
const results = []
for (const group of asked.length ? asked : Object.keys(groups)) {
  results.push(...(await Promise.all(start(group))))
}
const names = (status) => results.filter((r) => r.status === status).map((r) => r.name)
const failed = names("failed")
const skipped = names("skipped")
if (failed.length) {
  console.log(`\n${failed.length} of ${results.length} checks failed in ${seconds(started)}: ${failed.join(", ")}`)
  if (skipped.length) console.log(`Not run: ${skipped.join(", ")}`)
  process.exitCode = 1
} else console.log(`\nAll ${results.length} checks passed in ${seconds(started)}`)
