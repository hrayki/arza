import { expect } from "playwright/test"
import { test } from "vitest"
import { openView, silence } from "./host"

import type { Page } from "playwright"

type Member = { id: string; title: string; label?: string; position: number }
type Saved = { id: string; items: { id: string; label: string; position?: number }[] }

const colour = { id: "c", title: "The Colour of Magic", label: "1", position: 1 }
const light = { id: "l", title: "The Light Fantastic", label: "2", position: 2 }
const rites = { id: "r", title: "Equal Rites", position: 3.5 }

async function openSeries(members: Member[], canEdit = true) {
  const library = { members, down: false, deaf: false }
  const host = await openView("series", {
    series_members: ({ id, offset = 0 }: { id: string; offset?: number }) => {
      if (library.down) throw new Error("the server is restarting")
      const end = offset + 2
      return {
        id,
        title: "Discworld",
        kind: "book",
        can_edit: canEdit,
        members: library.members.slice(offset, end),
        next_offset: end < library.members.length ? end : undefined,
      }
    },
    set_series: ({ items }: Saved) => {
      if (library.deaf) return silence
      library.members = items.map((item, i) => ({ ...library.members.find((m) => m.id === item.id)!, position: i + 1, ...item }))
      return { members: items.length }
    },
  })
  await host.asked({ id: "discworld" })
  await host.answered({})
  const row = (title: string) => host.view.getByRole("listitem").filter({ hasText: title })
  return {
    ...host,
    library,
    handle: (title: string) => host.view.getByRole("button", { name: `Move “${title}”` }),
    label: (title: string) => host.view.getByRole("textbox", { name: `Label for “${title}”` }),
    row,
    save: host.view.getByRole("button", { name: "Save order" }),
    order: host.view.getByRole("listitem").locator(".title"),
    saved: () => host.calls.filter((c) => c.name === "set_series").map((c) => c.arguments),
  }
}

test("the arrow keys move a title, and saving sends the new order and tells the AI", async () => {
  const { page, view, handle, save, order, saved, toldModel } = await openSeries([colour, light, rites])
  await expect(order).toHaveText(["The Colour of Magic", "The Light Fantastic", "Equal Rites"])
  await expect(save).toBeDisabled()

  await handle("The Colour of Magic").focus()
  await page.keyboard.press("ArrowDown")
  await page.keyboard.press("ArrowDown")
  await expect(order).toHaveText(["The Light Fantastic", "Equal Rites", "The Colour of Magic"])
  await expect(view.getByText("“The Colour of Magic” is now 3 of 3.")).toBeAttached()
  await save.click()

  await expect(view.getByText("Saved.")).toBeVisible()
  expect(saved()).toEqual([
    {
      id: "discworld",
      items: [
        { id: "l", label: "2" },
        { id: "r", label: "" },
        { id: "c", label: "1" },
      ],
    },
  ])
  await expect
    .poll(() => toldModel)
    .toEqual(["The user reordered the series “Discworld” in Arza: 1. The Light Fantastic (2); 2. Equal Rites; 3. The Colour of Magic (1)."])
})

test("dragging a title moves it", async () => {
  const { page, handle, order, row, save } = await openSeries([colour, light, rites])
  await handle("Equal Rites").hover()
  await page.mouse.down()
  const top = (await row("The Colour of Magic").boundingBox())!
  await page.mouse.move(top.x + 20, top.y + 4, { steps: 8 })
  await page.mouse.up()
  await expect(order).toHaveText(["Equal Rites", "The Colour of Magic", "The Light Fantastic"])
  await expect(save).toBeEnabled()
})

async function frameBottom(page: Page) {
  const frame = (await page.locator("iframe").boundingBox())!
  return frame.y + frame.height
}

test("a drag goes on when an answer arrives, and ends when it is let go outside the view", async () => {
  const { page, answered, handle, order, row } = await openSeries([colour, light, rites])
  await handle("The Colour of Magic").hover()
  await page.mouse.down()
  const next = (await row("The Light Fantastic").boundingBox())!
  await page.mouse.move(next.x + 20, next.y + next.height - 4, { steps: 4 })
  await answered({})
  await expect(order).toHaveText(["The Light Fantastic", "The Colour of Magic", "Equal Rites"])
  await page.mouse.move(60, (await frameBottom(page)) + 15, { steps: 8 })
  await page.mouse.up()
  await expect(order).toHaveText(["The Light Fantastic", "Equal Rites", "The Colour of Magic"])
  await page.mouse.move(60, 90, { steps: 4 })
  await expect(order).toHaveText(["The Light Fantastic", "Equal Rites", "The Colour of Magic"])
})

test("what the AI does meanwhile doesn't take away unsaved changes", async () => {
  const { page, view, asked, answered, handle, label, order, save, saved, library } = await openSeries([colour, light])
  await label("The Light Fantastic").fill("Two")
  await handle("The Light Fantastic").focus()
  await page.keyboard.press("Home")
  library.members = [colour, light, rites]
  await asked({ id: "discworld" })
  await answered({})
  await expect(view.getByRole("status").filter({ hasText: "meanwhile" })).toBeVisible()
  await expect(order).toHaveText(["The Light Fantastic", "The Colour of Magic"])
  await expect(label("The Light Fantastic")).toHaveValue("Two")

  await view.getByRole("button", { name: "Undo changes" }).click()
  await expect(order).toHaveText(["The Colour of Magic", "The Light Fantastic", "Equal Rites"])
  await expect(save).toBeDisabled()
  expect(saved()).toEqual([])
})

test("another series asked for while editing waits, and the edits go to the first", async () => {
  const { asked, answered, label, save, calls, view } = await openSeries([colour, light])
  await label("The Light Fantastic").fill("Two")
  await asked({ id: "other" })
  await answered({})
  await save.click()
  await expect(view.getByText("Saved.")).toBeVisible()
  expect(calls.filter((c) => c.name === "set_series").map((c) => (c.arguments as Saved).id)).toEqual(["discworld"])
  await expect.poll(() => (calls.at(-1)!.arguments as { id: string }).id).toBe("other")
})

test("when the chat closes while saving, it can be saved again and the keyboard stays put", async () => {
  const { page, view, label, save, library, request } = await openSeries([colour, light])
  await label("The Light Fantastic").fill("Two")
  library.deaf = true
  await save.focus()
  await page.keyboard.press("Enter")
  const button = view.getByRole("button", { name: /^Sav/ })
  await expect(button).toHaveText("Saving…")
  await expect(button).toBeFocused()
  await request("ui/resource-teardown")
  await expect(view.getByRole("alert")).toContainText("Your changes are still here.")
  await expect(save).toBeEnabled()
  await expect(save).toBeFocused()
  library.deaf = false
  await page.keyboard.press("Enter")
  await expect(view.getByText("Saved.")).toBeVisible()
  await expect(save).toBeFocused()
})

test("changing only a label keeps every title's position", async () => {
  const { view, label, save, saved } = await openSeries([colour, light, rites])
  await label("Equal Rites").fill(" Witches 1 ")
  await save.click()
  await expect(view.getByText("Saved.")).toBeVisible()
  expect(saved()).toEqual([
    {
      id: "discworld",
      items: [
        { id: "c", label: "1", position: 1 },
        { id: "l", label: "2", position: 2 },
        { id: "r", label: "Witches 1", position: 3.5 },
      ],
    },
  ])
})

test("undoing puts the order and the labels back", async () => {
  const { page, view, handle, label, order, save } = await openSeries([colour, light])
  await label("The Light Fantastic").fill("Two")
  await handle("The Light Fantastic").focus()
  await page.keyboard.press("Home")
  await expect(order).toHaveText(["The Light Fantastic", "The Colour of Magic"])
  await view.getByRole("button", { name: "Undo changes" }).click()
  await expect(order).toHaveText(["The Colour of Magic", "The Light Fantastic"])
  await expect(label("The Light Fantastic")).toHaveValue("2")
  await expect(save).toBeDisabled()
})

test("a series that gained a title meanwhile isn't saved over", async () => {
  const { page, view, handle, order, save, saved, library } = await openSeries([colour, light])
  await handle("The Light Fantastic").focus()
  await page.keyboard.press("ArrowUp")
  library.members = [colour, light, rites]
  await save.click()

  await expect(view.getByRole("alert")).toHaveText(/^This series changed while you were ordering it/)
  await expect(order).toHaveText(["The Light Fantastic", "The Colour of Magic", "Equal Rites"])
  expect(saved()).toEqual([])

  await save.click()
  await expect(view.getByText("Saved.")).toBeVisible()
  expect(library.members.map((m) => m.id)).toEqual(["l", "c", "r"])
})

test("a title taken out of the series meanwhile isn't put back", async () => {
  const { page, view, handle, order, save, saved, library } = await openSeries([colour, light, rites])
  await handle("Equal Rites").focus()
  await page.keyboard.press("Home")
  library.members = [colour, rites]
  await save.click()
  await expect(view.getByRole("alert")).toHaveText(/^This series changed while you were ordering it/)
  await expect(order).toHaveText(["Equal Rites", "The Colour of Magic"])
  expect(saved()).toEqual([])
})

test("when saving fails, the changes stay and it says why", async () => {
  const { view, label, save, library } = await openSeries([colour, light])
  await label("The Light Fantastic").fill("Two")
  library.down = true
  await save.click()
  await expect(view.getByRole("alert")).toHaveText("Couldn't save. The server is restarting. Your changes are still here.")
  await expect(label("The Light Fantastic")).toHaveValue("Two")
  await expect(save).toBeEnabled()
})

test("with access that can only read, the order shows and nothing can be moved", async () => {
  const { view, order } = await openSeries([colour, light], false)
  await expect(order).toHaveText(["The Colour of Magic", "The Light Fantastic"])
  await expect(view.getByText(/^This connection can only read your library/)).toBeVisible()
  await expect(view.getByRole("button")).toHaveCount(0)
  await expect(view.getByRole("textbox")).toHaveCount(0)
})
