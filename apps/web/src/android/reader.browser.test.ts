import { afterEach, expect, test } from "vitest"
import type { ToApp } from "./messages"
import { openReader } from "./reader"

const told: ToApp[] = []
const lines = Array.from({ length: 200 }, (_, n) => `<p>Line ${n} of a long article.</p>`).join("")
const drawn = () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)))
const reads = () => told.filter((message) => message.is === "read")
const place = () => reads().at(-1)?.percent

function open() {
  window.arzaApp = { postMessage: (message) => told.push(JSON.parse(message) as ToApp), onmessage: null }
  const article = { html: lines, hasPage: false, readTo: 60, look: { size: 18, width: 42 } }
  const reader = openReader(1, article, { body: () => "", rewrite: () => {} })
  document.body.replaceChildren(reader.box)
  reader.start()
  return reader
}

afterEach(() => {
  told.length = 0
  document.body.replaceChildren()
})

test("a page that moves by itself doesn't count as reading on, and a finger does", async () => {
  const reader = open()
  await drawn()
  scrollBy(0, 400)
  await drawn()
  expect(reads().map(({ moved }) => moved)).not.toContain(true)
  dispatchEvent(new Event("touchstart"))
  scrollBy(0, 400)
  await drawn()
  expect(reads().map(({ moved }) => moved)).toContain(true)
  reader.close()
})

test("the place in the text stays when a picture above arrives late or the text gets bigger", async () => {
  const reader = open()
  document.documentElement.style.overflowAnchor = "none"
  const picture = document.createElement("div")
  picture.style.height = "900px"
  reader.box.prepend(picture)
  await drawn()
  expect(place()).toBe(60)
  reader.look({ size: 23, width: 42 })
  await drawn()
  scrollBy(0, 1)
  await drawn()
  expect(place()).toBe(60)
  document.documentElement.style.overflowAnchor = ""
  reader.close()
})

test("a place read elsewhere is gone to until you scroll yourself", async () => {
  const reader = open()
  await drawn()
  reader.readElsewhere(30)
  await drawn()
  expect(place()).toBe(30)
  expect(reads().map(({ moved }) => moved)).not.toContain(true)
  dispatchEvent(new Event("touchstart"))
  scrollBy(0, 200)
  await drawn()
  const own = place()
  reader.readElsewhere(80)
  await drawn()
  expect(place()).toBe(own)
  reader.close()
})
