// Keeps pages on the shared pieces and the scales: fails the check when one grows its own title, tabs, chips or
// colours, or sets a type size or a corner that isn't on the scale.
import { readdirSync, readFileSync, statSync } from "node:fs"
import { join, relative } from "node:path"

const root = new URL("../src/", import.meta.url).pathname

const rules = [
  {
    what: "a page title of its own: use PageHeader from components/page.tsx",
    find: /<h1[\s>]/,
    allow: [
      "components/page.tsx",
      "components/route-error.tsx",
      "features/auth/",
      "features/home/home-page.tsx",
      "features/chat/chat-page.tsx",
      "features/files/folders.tsx",
      "features/today/today-page.tsx",
      "features/today/week-page.tsx",
      "features/music/music-item-page.tsx",
      "features/training/training-page.tsx",
      "features/library/article-reader.tsx",
    ],
  },
  {
    what: "tabs of its own: give PageHeader its tabs, or use SegmentedControl for a small switch",
    find: /role="tablist"/,
    allow: ["components/page.tsx", "features/workspace/workspace.tsx", "features/browser/browser-panel.tsx"],
  },
  {
    what: "filter chips of its own: use FilterChips from components/page.tsx",
    find: /rounded-full px-3 py-1 text-xs/,
    allow: ["components/page.tsx"],
  },
  {
    what: "a colour written out: use a token from index.css",
    find: /#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b(?![0-9a-zA-Z])/,
    allow: ["features/library/bits.tsx", "features/calendar/calendars.tsx", "features/settings/account-settings.tsx"],
  },
]

const sizes = [10, 11, 12, 13, 14, 15, 16, 17, 18, 20, 24, 32]
const corners = ["none", "md", "xl", "2xl", "full", "[3px]", "[1px]", "[inherit]", "[2px_5px_5px_2px]"]

/** A type size or a corner outside the scale (design.md): sizes of 40 px and up are a page's one big number or date. */
function offScale(line) {
  const out = []
  for (const m of line.matchAll(/(?<![\w-])text-\[(\d+(?:\.\d+)?)(px|rem)\]/g)) {
    const px = Number(m[1]) * (m[2] === "rem" ? 16 : 1)
    if (px < 40 && !(m[2] === "px" && sizes.includes(px))) out.push(`${m[0]}: a type size off the scale (${sizes.join(", ")} px)`)
  }
  for (const m of line.matchAll(/(?<![\w-])text-(3xl|4xl|5xl|6xl|7xl)(?![\w-])/g)) out.push(`${m[0]}: a type size off the scale`)
  for (const m of line.matchAll(/(?<![\w-])rounded(?:-([trblse]{1,2}))?(?:-(none|xs|sm|md|lg|xl|2xl|3xl|full|\[[^\]]+\]))?(?![\w\-[])/g)) {
    if (!corners.includes(m[2] ?? "")) out.push(`${m[0]}: a corner off the scale (rounded-md, -xl, -2xl, -full, -[3px])`)
  }
  return out
}

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name)
    return statSync(path).isDirectory() ? files(path) : path.endsWith(".tsx") ? [path] : []
  })
}

const found = []
for (const path of files(root)) {
  const name = relative(root, path)
  const lines = readFileSync(path, "utf8").split("\n")
  for (const rule of rules) {
    if (rule.allow.some((a) => name.startsWith(a))) continue
    lines.forEach((line, i) => {
      if (rule.find.test(line)) found.push(`${name}:${i + 1}  ${rule.what}`)
    })
  }
  lines.forEach((line, i) => {
    for (const what of offScale(line)) found.push(`${name}:${i + 1}  ${what}`)
  })
}

if (found.length) {
  console.error(found.join("\n"))
  process.exit(1)
}
