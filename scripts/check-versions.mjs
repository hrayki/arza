import { readdirSync, readFileSync } from "node:fs"

const read = (path) => readFileSync(new URL(`../${path}`, import.meta.url), "utf8")
const tools = Object.fromEntries([...read("mise.toml").matchAll(/^(\w+) = "([^"]+)"$/gm)].map((m) => [m[1], m[2]]))
const java = tools.java.replace(/^\D+/, "")
const minor = tools.go.split(".").slice(0, 2).join(".")
const workflows = readdirSync(new URL("../.github/workflows", import.meta.url)).map((f) => `.github/workflows/${f}`)

const wanted = [
  ["apps/api/go.mod", /^go (\S+)$/gm, tools.go],
  ["package.json", /"packageManager": "pnpm@([^"+]+)/g, tools.pnpm],
  ["Dockerfile", /^FROM .*\bnode:([\d.]+)/gm, tools.node],
  ["Dockerfile", /^FROM .*\bgolang:([\d.]+)/gm, minor],
  ...workflows.flatMap((f) => [
    [f, /\bjava-version: *["']?([\w.]+)/g, java],
    [f, /\bnode-version: *["']?([\w.]+)/g, tools.node],
    [f, /\bgo-version: *["']?([\w.]+)/g, tools.go],
  ]),
]

for (const [file, pattern, want] of wanted) {
  const found = [...read(file).matchAll(pattern)]
  if (!found.length && !file.startsWith(".github/")) {
    console.error(`${file}: no version matches ${pattern}, so scripts/check-versions.mjs can't compare it with mise.toml.`)
    process.exitCode = 1
  }
  for (const [text, version] of found) {
    if (version === want) continue
    console.error(`${file}: "${text.trim()}" doesn't match mise.toml, which has ${want}. Change them together.`)
    process.exitCode = 1
  }
}
