import { describe, expect, test } from "vitest"
import { arrange, best, linkIn } from "./arrange"

const row = (label: string) => ({ key: label, label })

const offered = (typed: string, found: string[] = [], { dated = false, link = false } = {}) =>
  arrange(typed, dated, {
    pages: ["Calendar", "Music", "Notes"].map(row),
    commands: [row("New note"), row("New folder"), { ...row("Change password"), words: "account" }],
    found: [{ heading: "Found", rows: found.map(row) }],
    article: link ? row("Save article") : undefined,
    note: row("note"),
    task: row("task"),
    event: row("event"),
    lookUps: ["movie", "book"].map(row),
  }).flatMap((group) => group.rows.map((r) => r.label))

describe("what Enter does with what was typed", () => {
  test.each([
    ["opens what is in the library under those words", offered("dune", ["Dune", "Dune Messiah"]), "Dune"],
    ["adds a note when nothing is found", offered("holiday ideas"), "note"],
    ["adds a task when a date was read", offered("pay rent tomorrow", ["Pay rent 2025"], { dated: true }), "task"],
    [
      "opens an item named exactly that, even with a date in it",
      offered("Dinner tonight", ["Dinner tonight"], { dated: true }),
      "Dinner tonight",
    ],
    ["goes to a page by the start of its name", offered("cal", ["Calorie list"]), "Calendar"],
    ["runs a command by its name", offered("new note", ["A new note about notes"]), "New note"],
    ["runs a command by what it makes", offered("folder", ["A folder of maps"]), "New folder"],
    ["goes to a setting by what it is about", offered("account"), "Change password"],
    ["saves a link", offered("https://example.com/a", ["https://example.com/a"], { link: true }), "Save article"],
  ])("%s", (_, rows, first) => {
    expect(rows[0]).toBe(first)
  })

  test("and every way to add is still offered below what was found", () => {
    expect(offered("dune", ["Dune"])).toEqual(["Dune", "note", "task", "event", "movie", "book"])
  })
})

test("a few of each part are shown, in the order of their best, with how many there are", () => {
  const hits = ["b1", "a1", "b2", "b3", "b4", "a2", "c1", "a3", "c2", "c3"]
  expect(best(hits, (hit) => hit[0])).toEqual([
    { part: "b", items: ["b1", "b2", "b3"], all: 4 },
    { part: "a", items: ["a1", "a2", "a3"], all: 3 },
    { part: "c", items: ["c1", "c2"], all: 3 },
  ])
})

test.each([
  ["https://example.com/a?b=c", "https://example.com/a?b=c"],
  [" http://example.com ", "http://example.com"],
  ["www.example.com", "https://www.example.com"],
  ["blog.example.com/2026/post", "https://blog.example.com/2026/post"],
  ["example.com", undefined],
  ["notes.txt", undefined],
  ["read https://example.com/a", undefined],
  ["and/or", undefined],
  ["https://localhost", undefined],
])("the link in %j is %s", (typed, link) => {
  expect(linkIn(typed)).toBe(link)
})
