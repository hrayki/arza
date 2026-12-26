import { execFileSync } from "node:child_process"
import { pathToFileURL } from "node:url"

export const CI_JOBS = ["repo", "server", "web", "android", "image"]

export const CODEQL_LANGUAGES = [
  { language: "go", buildMode: "manual" },
  { language: "javascript-typescript", buildMode: "none" },
  { language: "java-kotlin", buildMode: "manual" },
  { language: "actions", buildMode: "none" },
]

const BRANCHES = new Set(["main", "next"])

export const ANDROID_WEB_PATTERNS = [
  /^apps\/web\/src\/android\/(?!.*\.test\.).+$/,
  /^apps\/web\/src\/features\/editor\/(?!.*\.test\.).+$/,
  /^apps\/web\/src\/features\/library\/(article-text\.ts|bits\.tsx)$/,
  /^apps\/web\/src\/(article|tokens)\.css$/,
  /^apps\/web\/(android\.html|package\.json|tsconfig\.json|vite\.android\.config\.ts|vite\.shared\.ts)$/,
]

const CI_REACH = [
  [/^(docs\/.*|[^/]+\.md|LICENSE|\.gitignore)$/, []],
  [/^apps\/web\/src\/api\/openapi\.json$/, CI_JOBS],
  [/^apps\/api\/.*$/, ["repo", "server", "image"]],
  ...ANDROID_WEB_PATTERNS.map((pattern) => [pattern, ["repo", "web", "android", "image"]]),
  [/^apps\/web\/.*$/, ["repo", "web", "image"]],
  [/^apps\/android\/.*$/, ["repo", "android"]],
  [/^testdata\/.*$/, ["repo", "server", "web", "android"]],
  [/^(Dockerfile|\.dockerignore|scripts\/smoke-image\.mjs)$/, ["repo", "image"]],
  [/^scripts\/gen-(kotlin|icons)\.mjs$/, ["repo", "web", "android"]],
  [/^scripts\/check-openapi\.mjs$/, ["repo", "server"]],
  [/^scripts\/(guard|check-versions|source|ci-plan).*$/, ["repo"]],
  [/^\.github\/workflows\/(codeql|release)\.yml$/, ["repo"]],
]

const CODEQL_REACH = [
  [/^(docs\/.*|[^/]+\.md|LICENSE|\.gitignore)$/, []],
  [/^apps\/api\/.*$/, ["go"]],
  [/^(apps\/web\/.*|scripts\/.*|package\.json|pnpm-lock\.yaml)$/, ["javascript-typescript"]],
  [/^apps\/android\/.*$/, ["java-kotlin"]],
  [/^\.github\/workflows\/.*$/, ["actions"]],
]

function match(path, table, fallback) {
  const hit = table.find(([pattern]) => pattern.test(path))
  return hit ? hit[1] : fallback
}

export function affectedCi(paths) {
  const reached = new Set()
  for (const path of paths) {
    for (const job of match(path, CI_REACH, CI_JOBS)) reached.add(job)
  }
  return CI_JOBS.filter((job) => reached.has(job))
}

export function affectedCodeql(paths) {
  const all = CODEQL_LANGUAGES.map((entry) => entry.language)
  const reached = new Set()
  for (const path of paths) {
    for (const lang of match(path, CODEQL_REACH, all)) reached.add(lang)
  }
  return CODEQL_LANGUAGES.filter((entry) => reached.has(entry.language))
}

export function plan({ workflow, event, sha, before, green, isAncestor, changed }) {
  const all = workflow === "codeql" ? CODEQL_LANGUAGES : CI_JOBS
  const affected = workflow === "codeql" ? affectedCodeql : affectedCi
  let base = null
  if (event === "push") {
    if (green.includes(sha)) return []
    base = green.find((candidate) => isAncestor(candidate, sha)) ?? null
  } else if (event === "pull_request") {
    base = before || null
  }
  if (!base) return all
  return affected(changed(base, sha))
}

function greenCommits(repo, workflow) {
  const path = `repos/${repo}/actions/workflows/${workflow}.yml/runs?event=push&status=success&per_page=100`
  const out = execFileSync("gh", ["api", path], { encoding: "utf8" })
  const runs = JSON.parse(out).workflow_runs ?? []
  return runs.filter((run) => BRANCHES.has(run.head_branch)).map((run) => run.head_sha)
}

function isAncestor(oldSha, newSha) {
  try {
    execFileSync("git", ["cat-file", "-e", `${oldSha}^{commit}`], { stdio: "ignore" })
    execFileSync("git", ["merge-base", "--is-ancestor", oldSha, newSha], { stdio: "ignore" })
    return true
  } catch {
    return false
  }
}

function changed(base, head) {
  const out = execFileSync("git", ["diff", "--name-only", "--no-renames", "-z", `${base}^{commit}`, `${head}^{commit}`, "--"], {
    encoding: "utf8",
  })
  return out.split("\0").filter(Boolean)
}

function main() {
  const idx = process.argv.indexOf("--workflow")
  const workflow = idx >= 0 ? process.argv[idx + 1] : "ci"
  if (workflow !== "ci" && workflow !== "codeql") {
    console.error(`unknown workflow: ${workflow}`)
    process.exit(2)
  }
  const event = process.env.GITHUB_EVENT_NAME ?? ""
  const sha = process.env.GITHUB_SHA ?? ""
  const repo = process.env.GITHUB_REPOSITORY ?? ""
  const green = event === "push" && repo ? greenCommits(repo, workflow) : []
  const out = plan({
    workflow,
    event,
    sha,
    before: process.env.BASE_SHA ?? "",
    green,
    isAncestor,
    changed,
  })
  const key = workflow === "codeql" ? "languages" : "jobs"
  console.log(`${key}=${JSON.stringify(out)}`)
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main()
}
