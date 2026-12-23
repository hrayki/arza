import { expect, test } from "vitest"
import type { FromApp, ToApp } from "./messages"

const told: ToApp[] = []
const say = (message: FromApp) => window.arzaApp?.onmessage?.(new MessageEvent("message", { data: JSON.stringify(message) }))

test("an article's first highlight shows its notes, and nothing in them is wider than the screen", async () => {
  window.arzaApp = { postMessage: (message) => told.push(JSON.parse(message) as ToApp), onmessage: null }
  await import("./main")
  const article = { html: "<p>A passage worth keeping.</p>", hasPage: false, readTo: 0, look: { size: 18, width: 42 } }
  say({ is: "open", doc: 1, title: "An article", body: "", revision: 0, article })
  const editor = document.querySelector<HTMLElement>(".cm-content")
  expect(editor?.checkVisibility()).toBe(false)

  const passage = document.querySelector(".article-copy p")
  if (passage) getSelection()?.selectAllChildren(passage)
  say({ is: "highlight", doc: 1 })
  expect(told).toContainEqual(expect.objectContaining({ is: "typed", body: "> A passage worth keeping.\n" }))
  expect(editor?.checkVisibility()).toBe(true)

  const measuring = document.createElement("div")
  measuring.style.cssText = "position: absolute; width: 99999px; height: 1px"
  editor?.append(measuring)
  expect(document.documentElement.scrollWidth).toBe(document.documentElement.clientWidth)
  say({ is: "close", doc: 1 })
})

test("Enter in the title goes on to the text, also while a keyboard is still composing the last word", async () => {
  window.arzaApp ??= { postMessage: (message) => told.push(JSON.parse(message) as ToApp), onmessage: null }
  await import("./main")
  say({ is: "open", doc: 2, title: "Garden pl", body: "", revision: 0, focus: "title" })
  const title = document.querySelector<HTMLTextAreaElement>(".title")
  const enter = (value: string, inputType: string) => {
    title?.setRangeText(value, title.value.length, title.value.length, "end")
    title?.dispatchEvent(new InputEvent("input", { bubbles: true, inputType, data: value }))
  }
  enter("an\nor two", "insertFromPaste")
  expect(document.activeElement).toBe(title)
  enter("\n", "insertCompositionText")
  expect(title?.value).toBe("Garden plan or two")
  expect(document.activeElement).toBe(document.querySelector(".cm-content"))
  expect(told.findLast((message) => message.is === "typed")).toMatchObject({ title: "Garden plan or two" })
  say({ is: "close", doc: 2 })
})
