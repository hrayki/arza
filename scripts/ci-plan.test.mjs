import assert from "node:assert/strict"
import { existsSync, readFileSync } from "node:fs"
import path from "node:path"
import { test } from "node:test"
import { ANDROID_WEB_PATTERNS, CI_JOBS, CODEQL_LANGUAGES, affectedCi, affectedCodeql, plan } from "./ci-plan.mjs"

const root = path.dirname(import.meta.dirname)
const webSrc = path.join(root, "apps/web/src")

function resolveImport(base, spec) {
  let target = null
  if (spec.startsWith("@/")) target = path.join(webSrc, spec.slice(2))
  else if (spec.startsWith(".")) target = path.resolve(path.dirname(base), spec)
  else return null
  for (const ext of ["", ".ts", ".tsx", ".js", ".css", "/index.ts", "/index.tsx"]) {
    const candidate = target + ext
    if (existsSync(candidate)) return candidate
  }
  return null
}

function androidWebClosure() {
  const visited = new Set()
  const queue = [path.join(webSrc, "android/main.ts")]
  while (queue.length) {
    const current = queue.shift()
    if (visited.has(current)) continue
    visited.add(current)
    const text = readFileSync(current, "utf8")
    for (const m of text.matchAll(/(?:from|import)\s+["']([^"']+)["']|import\(\s*["']([^"']+)["']\s*\)/g)) {
      const next = resolveImport(current, m[1] ?? m[2])
      if (next && !visited.has(next)) queue.push(next)
    }
  }
  return [...visited].map((file) => path.relative(root, file).replaceAll(path.sep, "/")).sort((a, b) => a.localeCompare(b))
}

test("docs-only changes skip all heavy CI and CodeQL jobs", () => {
  assert.deepEqual(affectedCi(["README.md", "docs/development.md"]), [])
  assert.deepEqual(affectedCodeql(["README.md", "docs/development.md"]), [])
})

test("web-only changes outside Android editor inputs skip server and android", () => {
  assert.deepEqual(affectedCi(["apps/web/src/features/calendar/CalendarPage.tsx"]), ["repo", "web", "image"])
  assert.deepEqual(
    affectedCodeql(["apps/web/src/features/calendar/CalendarPage.tsx"]).map((l) => l.language),
    ["javascript-typescript"],
  )
})

test("editor and shared web token changes trigger android too", () => {
  assert.deepEqual(affectedCi(["apps/web/src/features/editor/open-editor.ts"]), ["repo", "web", "android", "image"])
  assert.deepEqual(affectedCi(["apps/web/src/tokens.css"]), ["repo", "web", "android", "image"])
  assert.deepEqual(affectedCi(["apps/web/src/features/library/bits.tsx"]), ["repo", "web", "android", "image"])
})

test("server-only and android-only changes run only their own jobs", () => {
  assert.deepEqual(affectedCi(["apps/api/internal/service/notes.go"]), ["repo", "server", "image"])
  assert.deepEqual(affectedCi(["apps/android/app/src/main/kotlin/app/arza/MainActivity.kt"]), ["repo", "android"])
  assert.deepEqual(
    affectedCodeql(["apps/api/internal/service/notes.go"]).map((l) => l.language),
    ["go"],
  )
  assert.deepEqual(
    affectedCodeql(["apps/android/app/src/main/kotlin/app/arza/MainActivity.kt"]).map((l) => l.language),
    ["java-kotlin"],
  )
})

test("unknown or shared root files fall back to all jobs", () => {
  assert.deepEqual(affectedCi(["mise.toml"]), CI_JOBS)
  assert.deepEqual(affectedCi(["pnpm-lock.yaml"]), CI_JOBS)
  assert.deepEqual(affectedCi(["VERSION"]), CI_JOBS)
  assert.deepEqual(affectedCi(["apps/web/src/api/openapi.json"]), CI_JOBS)
  assert.deepEqual(affectedCi(["some/new/file.txt"]), CI_JOBS)
  assert.deepEqual(affectedCodeql(["mise.toml"]), CODEQL_LANGUAGES)
})

test("plan skips already-green push commits and runs everything on workflow_dispatch", () => {
  assert.deepEqual(
    plan({
      workflow: "ci",
      event: "push",
      sha: "abc",
      before: "",
      green: ["abc"],
      isAncestor: () => false,
      changed: () => {
        throw new Error("should not diff an already-green commit")
      },
    }),
    [],
  )
  assert.deepEqual(
    plan({
      workflow: "ci",
      event: "workflow_dispatch",
      sha: "abc",
      before: "",
      green: ["abc"],
      isAncestor: () => true,
      changed: () => ["README.md"],
    }),
    CI_JOBS,
  )
  assert.deepEqual(
    plan({
      workflow: "codeql",
      event: "push",
      sha: "head",
      before: "",
      green: ["other", "base"],
      isAncestor: (oldSha) => oldSha === "base",
      changed: (base, head) => {
        assert.equal(base, "base")
        assert.equal(head, "head")
        return ["apps/api/cmd/arza/main.go"]
      },
    }),
    [{ language: "go", buildMode: "manual" }],
  )
})

test("every file imported by the Android web editor is covered by buildEditor and ci-plan", () => {
  const gradle = readFileSync(path.join(root, "apps/android/app/build.gradle.kts"), "utf8")
  for (const file of androidWebClosure()) {
    assert.ok(
      ANDROID_WEB_PATTERNS.some((pattern) => pattern.test(file)),
      `${file} is imported by apps/web/src/android/main.ts; add it to ANDROID_WEB_PATTERNS in scripts/ci-plan.mjs and buildEditor in apps/android/app/build.gradle.kts`,
    )
    const rel = file.replace(/^apps\/web\//, "")
    const coveredInGradle = rel.startsWith("src/android/") || rel.startsWith("src/features/editor/") || gradle.includes(`"${rel}"`)
    assert.ok(
      coveredInGradle,
      `${file} is imported by apps/web/src/android/main.ts; add "${rel}" to buildEditor in apps/android/app/build.gradle.kts`,
    )
  }
})
