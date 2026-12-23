import { act, useEffect, useState } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test } from "vitest"
import type { RouterHistory } from "@tanstack/react-router"
import { layeredHistory, useLayer } from "./layers"

let root: Root
let history: RouterHistory
const show = (names: string[]) => window.dispatchEvent(new CustomEvent("show", { detail: names }))
let refuses = false

function Layer({ onClose }: { onClose: () => void }) {
  useLayer(true, onClose)
  return null
}

function Page() {
  const [open, setOpen] = useState<string[]>([])
  useEffect(() => {
    const listen = (e: Event) => setOpen((e as CustomEvent<string[]>).detail)
    window.addEventListener("show", listen)
    return () => window.removeEventListener("show", listen)
  }, [])
  const close = (name: string) => {
    if (!refuses) setOpen((names) => names.filter((n) => n !== name))
    else if (name === "event") setOpen(["event", "are you sure"])
  }
  return (
    <>
      <output>{open.join(" + ")}</output>
      {open.map((name) => (
        <Layer key={name} onClose={() => close(name)} />
      ))}
    </>
  )
}

const shown = () => document.querySelector("output")!.textContent
const place = () => window.location.pathname
const steps = (): unknown => window.history.state?.layers ?? 0
const settled = async (what: string, many: number) => {
  await expect.poll(() => [shown(), steps()]).toEqual([what, many])
}

beforeEach(async () => {
  refuses = false
  history = layeredHistory()
  history.push("/before", {})
  history.flush()
  history.push("/page", {})
  history.flush()
  root = createRoot(document.body.appendChild(document.createElement("div")))
  await act(async () => root.render(<Page />))
})

afterEach(async () => {
  await act(async () => root.unmount())
  await expect.poll(steps).toBe(0)
  history.destroy()
})

test("Back closes one layer at a time, and leaves the page only when none is open", async () => {
  await act(async () => show(["event", "are you sure"]))
  await settled("event + are you sure", 2)
  window.history.back()
  await settled("event", 1)
  window.history.back()
  await settled("", 0)
  expect(place()).toBe("/page")
  window.history.back()
  await expect.poll(place).toBe("/before")
})

test("closing takes the steps back, so the next Back leaves the page", async () => {
  await act(async () => show(["event", "are you sure"]))
  await settled("event + are you sure", 2)
  await act(async () => show([]))
  await settled("", 0)
  window.history.back()
  await expect.poll(place).toBe("/before")
})

test("a dialog that asks first keeps its step when the answer is to stay", async () => {
  await act(async () => show(["event"]))
  await settled("event", 1)
  refuses = true
  window.history.back()
  await settled("event + are you sure", 2)
  refuses = false
  window.history.back()
  await settled("event", 1)
  expect(place()).toBe("/page")
})

test("going to another page from a dialog leaves no step behind", async () => {
  await act(async () => show(["search"]))
  await settled("search", 1)
  history.push("/found", {})
  await act(async () => show([]))
  await expect.poll(place).toBe("/found")
  await settled("", 0)
  window.history.back()
  await expect.poll(place).toBe("/page")
  await settled("", 0)
  window.history.back()
  await expect.poll(place).toBe("/before")
})
