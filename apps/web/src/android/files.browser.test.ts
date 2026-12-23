import { afterEach, beforeEach, expect, test } from "vitest"
import { page, userEvent } from "vitest/browser"
import type { FromApp, Opening, ToApp } from "./messages"

const told: ToApp[] = []
const say = (message: FromApp) => window.arzaApp?.onmessage?.(new MessageEvent("message", { data: JSON.stringify(message) }))
const body = () => told.flatMap((message) => (message.is === "typed" ? (message.body ?? []) : [])).at(-1)
const rows = () => [...document.querySelectorAll(".cm-sending")].map((row) => row.textContent)

const attach = (...keys: string[]) => say({ is: "attach", doc: 1, files: keys.map((key) => ({ key, name: `${key}.png` })) })
const settled = () => new Promise((resolve) => setTimeout(resolve, 20))

async function done(...keys: string[]) {
  for (const key of keys) {
    say({ is: "attached", doc: 1, key, id: key, title: `${key}.png`, picture: true })
    await settled()
  }
}

async function open(opening: Partial<Opening>) {
  window.arzaApp ??= { postMessage: (message) => told.push(JSON.parse(message) as ToApp), onmessage: null }
  await import("./main")
  say({ is: "open", doc: 1, title: "Trip", body: "", revision: 0, ...opening })
}

const look = { size: 18, width: 42 }
const lines = Array.from({ length: 80 }, (_, n) => `<p>Line ${n} of a long article.</p>`).join("")

beforeEach(() => void (told.length = 0))
afterEach(() => say({ is: "close", doc: 1 }))

test.each([
  ["one", "two", "three"],
  ["one", "three", "two"],
  ["two", "one", "three"],
  ["two", "three", "one"],
  ["three", "one", "two"],
  ["three", "two", "one"],
])("pictures picked together land once and in their order when they finish %s, %s, %s", async (...order) => {
  await open({ body: "Before\n\nAfter", place: { top: 0, from: 6, to: 6 } })
  attach("one", "two", "three")
  attach("one")
  attach("two", "three")
  expect(rows()).toHaveLength(3)
  await done(...order)
  expect(body()?.split(/\n{2,}/)).toEqual(["Before", "![one](arza:one)", "![two](arza:two)", "![three](arza:three)", "After"])
  expect(rows()).toEqual([])
})

test("a picture added elsewhere while another is still on its way doesn't wait for it", async () => {
  await open({ body: "First\n\nLast", place: { top: 0, from: 11, to: 11 } })
  attach("slow")
  document.querySelector<HTMLElement>(".cm-content")?.focus()
  await userEvent.keyboard("{Control>}{Home}{/Control}")
  attach("quick")
  await done("quick")
  expect(body()).toBe("![quick](arza:quick)\n\nFirst\n\nLast")
  await done("slow")
  expect(body()).toBe("![quick](arza:quick)\n\nFirst\n\nLast\n\n![slow](arza:slow)")
})

test("a file still on its way when a note is opened again goes to its end, and in an article to your notes", async () => {
  await open({ body: "First\nLast" })
  attach("one")
  await done("one")
  expect(body()).toBe("First\nLast\n\n![one](arza:one)")
  await open({ article: { html: lines, hasPage: false, readTo: 0, look } })
  expect(page.getByText("Your notes").query()?.checkVisibility()).toBe(false)
  attach("two")
  expect(page.getByText("Your notes").query()?.checkVisibility()).toBe(true)
  await done("two")
  expect(body()).toBe("![two](arza:two)\n\n")
})

test("a file that failed says why, and arrives when it is tried again here or in the app", async () => {
  await open({})
  attach("one", "two")
  say({ is: "failed", doc: 1, key: "one", why: "you stopped it" })
  say({ is: "failed", doc: 1, key: "two", why: "you stopped it" })
  expect(rows()[0]).toContain("one.png wasn’t added: you stopped it.")
  await page.getByRole("button", { name: "Try again" }).first().click()
  expect(told).toContainEqual({ is: "again", doc: 1, key: "one" })
  say({ is: "sent", doc: 1, key: "two", fraction: 0.5 })
  expect(rows()).toEqual(["Adding one.png… 0%", "Adding two.png… 50%"])
  await done("two", "one")
  expect(body()).toBe("![one](arza:one)\n\n![two](arza:two)\n\n")
})

test("the text of an article that arrives late is drawn, and what is being typed stays in sight", async () => {
  const article = { hasPage: false, readTo: 50, look }
  await open({ article })
  await page.getByRole("button", { name: "Write a note" }).click()
  await userEvent.keyboard("Half a th")
  const top = () => document.querySelector(".cm-content")?.getBoundingClientRect().top ?? 0
  say({ is: "copy", doc: 1, article: { ...article, html: lines } })
  await settled()
  await userEvent.keyboard("ought")
  expect(body()).toBe("Half a thought")
  expect(document.body.textContent).toContain("Line 79 of a long article.")
  const now = top()
  expect(now).toBeGreaterThan(0)
  expect(now).toBeLessThan(innerHeight)
  say({ is: "go", doc: 1, to: 20 })
  await settled()
  expect(top()).toBe(now)
})

test("an article opens at its top whatever was on the page before, and a page that couldn't be drawn is let go", async () => {
  await open({ body: "A long note.\n\n".repeat(200) })
  scrollTo(0, 2000)
  await settled()
  await open({ article: { html: lines, hasPage: false, readTo: 0, look } })
  await settled()
  expect(scrollY).toBe(0)
  say({ is: "close", doc: 7 })
  expect(told).toContainEqual({ is: "closed", doc: 7 })
})
