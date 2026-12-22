import { execFileSync } from "node:child_process"
import { readFileSync } from "node:fs"
import { dirname } from "node:path"
import { read } from "./source.mjs"

const isTest = (path) => path.endsWith("_test.go") || /^apps\/api\/internal\/\w+test\//.test(path)
const generated = /^\s*(\/\/|\/\*)[\s\S]{0,300}(Code generated|auto-generated)/
const licence = /copyright|spdx|licen[cs]e/i
const directive =
  /^\/\/(go:|line |export |nolint|lint:|\/ ?<reference)|^\/[/*]+\s*(@ts-|@vite|@vitest|@__|#__|# ?sourceMappingURL|oxlint-|eslint-|prettier-ignore|v8 ignore|noinspection|ktfmt|@formatter|language=)/

const noErrorInGo = new Set(["Cut", "CutPrefix", "CutSuffix", "LookupEnv", "RGBA"])

function balanced(code, from, stop) {
  let depth = 0
  for (let i = from; i < code.length; i++) {
    if (depth === 0 && stop(code[i], i)) return i
    if ("([{".includes(code[i])) depth++
    if (")]}".includes(code[i]) && --depth < 0) return i
  }
  return code.length
}

function goReturnsNoError(files) {
  const last = new Map()
  for (const { path, code } of files) {
    if (!path.endsWith(".go")) continue
    for (const m of code.matchAll(/^func (?:\([^)]*\) )?(\w+)(?:\[[^\]]*\])?\(/gm)) {
      const end = balanced(code, m.index + m[0].length, (c) => c === ")")
      const results = code
        .slice(
          end + 1,
          balanced(code, end + 1, (c) => c === "{" || c === "\n"),
        )
        .trim()
      const type = results
        .replace(/^\(|\)$/g, "")
        .split(",")
        .at(-1)
        .trim()
        .split(" ")
        .at(-1)
      last.set(m[1], last.get(m[1]) || type === "error")
    }
  }
  return (name) => (last.has(name) ? !last.get(name) : noErrorInGo.has(name))
}

function goIgnored(code, returnsNoError) {
  const at = []
  for (const m of code.matchAll(/(?<![\w.])_\s*:?=(?!=)\s*/g)) {
    const from = m.index + m[0].length
    const to = balanced(code, from, (c, i) => c === "\n" || c === ";" || (c === "{" && code[i - 1] === " "))
    const value = code.slice(from, to).trim()
    if (!value.endsWith(")") || value.startsWith("range ")) continue
    let depth = 0
    let open = value.length - 1
    for (; open >= 0; open--) {
      if (")]}".includes(value[open])) depth++
      if ("([{".includes(value[open]) && --depth === 0) break
    }
    const name = value
      .slice(0, open)
      .replace(/\[[^\]]*\]$/, "")
      .match(/\w+$/)?.[0]
    if (name && !returnsNoError(name)) at.push(m.index)
  }
  return at
}

const matches = (re) => (f) => [...f.code.matchAll(re)].map((m) => m.index)

const prose = (f) =>
  f.comments
    .filter((c, i) => !directive.test(c.text) && !(i === 0 && licence.test(c.text) && !f.code.slice(0, c.at).trim()))
    .map((c) => c.at)

const go = /\.go$/
const ts = /\.(ts|tsx|js|mjs)$/
const kotlin = /\.kts?$/

export const patterns = {
  "Go results ignored with _": {
    in: (path) => go.test(path) && !isTest(path),
    find: (f, all) => goIgnored(f.code, all.returnsNoError),
    instead: "return the error, handle it, or log it",
  },
  "time.Sleep in Go tests": {
    in: isTest,
    find: matches(/\btime\.Sleep\(/g),
    instead: "wait for the event itself: a channel, a response, the stored value",
  },
  "TypeScript casts to any, never or through unknown": {
    in: (path) => ts.test(path),
    find: matches(/\bas\s+(any|never|unknown\s+as)\b/g),
    instead: "narrow the value with a check, or fix the type it comes from",
  },
  "localStorage and sessionStorage outside apps/web/src/lib": {
    in: (path) => ts.test(path) && !path.startsWith("apps/web/src/lib/"),
    find: matches(/\b(localStorage|sessionStorage)\b/g),
    instead: "keep it behind a function in apps/web/src/lib, like usePersistentSet in use-persistent.ts",
  },
  "Kotlin !!": {
    in: (path) => kotlin.test(path),
    find: matches(/!!/g),
    instead: "use ?:, ?.let or requireNotNull with a message",
  },
  "Go comments": { in: (path) => go.test(path), find: prose, instead: "say it in the code, or in docs/" },
  "TypeScript and JavaScript comments": { in: (path) => ts.test(path), find: prose, instead: "say it in the code, or in docs/" },
  "Programs started outside internal/files/run.go": {
    in: (path) => /^apps\/api\/internal\/.*\.go$/.test(path) && !isTest(path) && path !== "apps/api/internal/files/run.go",
    find: matches(/\bexec\.Command(Context)?\(/g),
    instead: "use run in internal/files/run.go, which keeps the server's keys from the program and stops it when it hangs",
  },
  "SQL outside internal/store and internal/db": {
    in: (path) => /^apps\/api\/internal\/(?!store\/|db\/|testtools\/).*\.go$/.test(path) && !isTest(path),
    find: matches(/\.((Query|QueryRow|Exec|Prepare)Context|QueryRow|Exec|Prepare)\(/g),
    instead: "add a method to internal/store, which hides locked items from AI clients and whose test runs every statement",
  },
  "internal/store in the HTTP API and MCP server": {
    in: (path) => /^apps\/api\/internal\/(httpapi|mcpserver)\/.*\.go$/.test(path) && !isTest(path),
    find: (f) => [...f.text.matchAll(/"[^"\n]*\/internal\/store"/g)].map((m) => m.index),
    instead: "call internal/service, and put a type both need in internal/domain",
  },
  "Server addresses written by hand in the Android app": {
    in: (path) => /^apps\/android\/app\/src\/main\/.*\.kt$/.test(path),
    find: (f) => [...f.text.matchAll(/"\/(api|media)\//g)].map((m) => m.index),
    instead: "call the function in data/Schema.kt, or take the address from Paths; pnpm gen:api writes both from the server's description",
  },
  "Kotlin comments": { in: (path) => kotlin.test(path), find: prose, instead: "say it in the code, or in docs/" },
}

const language = (path) => (go.test(path) ? "go" : kotlin.test(path) ? "kotlin" : path.endsWith(".tsx") ? "tsx" : "ts")

export function count(sources) {
  const files = sources.filter((s) => !generated.test(s.text)).map((s) => ({ ...s, ...read(s.text, language(s.path)) }))
  const all = { returnsNoError: goReturnsNoError(files) }
  const found = {}
  for (const [name, p] of Object.entries(patterns)) {
    found[name] = files
      .filter((f) => p.in(f.path))
      .flatMap((f) =>
        p.find(f, all).map((at) => {
          const line = f.text.slice(0, at).split("\n").length
          return { path: f.path, line, text: f.text.split("\n")[line - 1].trim().slice(0, 100) }
        }),
      )
  }
  return found
}

export function compare(found, allowed, isNew = () => false) {
  const problems = []
  for (const [name, places] of Object.entries(found)) {
    const limit = allowed[name] ?? 0
    if (places.length > limit) {
      const added = places.filter(isNew)
      const show = added.length ? added : places
      problems.push(
        [
          `${name}: ${places.length}, and scripts/guard.json allows ${limit}. Instead, ${patterns[name].instead}.`,
          `  ${added.length ? "New on this branch" : "All of them"}:`,
          ...show.slice(0, 20).map((p) => `  ${p.path}:${p.line}  ${p.text}`),
          ...(show.length > 20 ? [`  and ${show.length - 20} more: node scripts/guard.mjs "${name}"`] : []),
        ].join("\n"),
      )
    } else if (places.length < limit) {
      problems.push(
        `${name}: down to ${places.length}. Lower its number in scripts/guard.json from ${limit} to ${places.length}, so it stays down.`,
      )
    }
  }
  for (const name of Object.keys(allowed))
    if (!found[name]) problems.push(`${name}: in scripts/guard.json, but the guard has no such pattern.`)
  return problems
}

const git = (...args) => execFileSync("git", args, { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], maxBuffer: 1 << 28 }).trim()

function base() {
  for (const args of [
    ["merge-base", "HEAD", "origin/main"],
    ["rev-parse", "--verify", "HEAD^1"],
  ]) {
    try {
      return git(...args)
    } catch {
      continue
    }
  }
}

function newPlaces() {
  const from = base()
  if (!from) return () => false
  const added = new Set()
  let path = ""
  for (const line of git("diff", "--unified=0", "--no-color", "--no-ext-diff", from).split("\n")) {
    if (line.startsWith("+++ ")) path = line.slice(6)
    const m = line.match(/^@@ -\S+ \+(\d+)(?:,(\d+))? @@/)
    if (m) for (let i = 0; i < Number(m[2] ?? 1); i++) added.add(`${path}:${Number(m[1]) + i}`)
  }
  const untracked = new Set(git("ls-files", "--others", "--exclude-standard").split("\n"))
  return (p) => untracked.has(p.path) || added.has(`${p.path}:${p.line}`)
}

if (import.meta.main) {
  process.chdir(dirname(import.meta.dirname))
  const paths = git("ls-files", "--cached", "--others", "--exclude-standard", "--deduplicate").split("\n")
  const deleted = new Set(git("ls-files", "--deleted").split("\n"))
  const sources = paths
    .filter((p) => (go.test(p) || ts.test(p) || kotlin.test(p)) && !deleted.has(p))
    .map((path) => ({ path, text: readFileSync(path, "utf8") }))
  const found = count(sources)
  const wanted = process.argv[2]
  if (wanted) {
    if (!found[wanted]) throw new Error(`No pattern called "${wanted}". There are: ${Object.keys(found).join(", ")}`)
    for (const p of found[wanted]) console.log(`${p.path}:${p.line}  ${p.text}`)
  } else {
    const problems = compare(found, JSON.parse(readFileSync("scripts/guard.json", "utf8")), newPlaces())
    if (problems.length) {
      console.error(problems.join("\n\n"))
      process.exitCode = 1
    }
  }
}
