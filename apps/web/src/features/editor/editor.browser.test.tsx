import "../../../test/server"
import { act, type ComponentProps, createRef } from "react"
import { createRoot, type Root } from "react-dom/client"
import { afterEach, beforeEach, expect, test } from "vitest"
import { page, userEvent } from "vitest/browser"
import type { NoteEntity } from "@/api/schema"
import { Edits, type Server } from "@/lib/edits"
import type { Attached } from "./attach"
import { MarkdownEditor, type MarkdownEditorHandle } from "./markdown-editor"
import { loadMaths } from "./maths"

const everything = `# Hamburg

Pack *light*, **four nights**, ~~no umbrella~~, \`code\`.

- [ ] Rain jacket
- [x] Shoes
  1. laces
  2. $5 and $10
- a plain one

> Said by somebody
> twice

The load is $F = \\frac{mg}{2}$ here.

$$
\\frac{a}{b}
$$

$$\\frac{broken$$

| Bed | This year | Next |
| --- | :-: | --- |
| Wall | a \\| b | ![x](https://example.org/a.png) |
| Shade

| Not | a table |
| --- |

![A plan](arza:01a29c91-3412-76ea-902d-431fd1e1770b)

\`\`\`js
const x = 1
\`\`\`

---

See [semver](https://semver.org) and <script>alert(1)</script>.
A [site whose name
goes on](https://example.org/long), an [item
too](arza:01a29c91-3412-76ea-902d-431fd1e1770b), a ![picture
too](arza:01a29c91-3412-76ea-902d-431fd1e1770b) and $a
+ b$ here.
\t
trailing  `

let root: Root
let text: string
let changes: number
const handle = createRef<MarkdownEditorHandle>()
const nothing = () => new Promise<Attached>(() => {})

type Hooks = Partial<Pick<ComponentProps<typeof MarkdownEditor>, "upload" | "onLate" | "onChange">>

const show = (body: string, hooks: Hooks = {}) => {
  text = body
  changes = 0
  return act(async () =>
    root.render(
      <MarkdownEditor
        ref={handle}
        initialValue={body}
        autoFocus
        onOpenEntity={() => {}}
        onChange={(value) => {
          text = value
          changes++
          hooks.onChange?.(value)
        }}
        upload={hooks.upload ?? nothing}
        onLate={hooks.onLate ?? (() => {})}
      />,
    ),
  )
}

const content = () => document.querySelector<HTMLElement>(".cm-content")!
const press = (keys: string) => userEvent.keyboard(keys)

beforeEach(() => {
  root = createRoot(document.body.appendChild(document.createElement("div")))
})

afterEach(() => act(async () => root.unmount()))

test("drawing a note and walking through all of it leaves its text alone", async () => {
  await show(everything)
  await act(loadMaths)
  await expect.poll(() => document.querySelectorAll(".katex").length).toBeGreaterThan(1)
  expect(document.querySelector("table")).not.toBeNull()
  expect(document.querySelector(".cm-content script")).toBeNull()

  const lines = everything.split("\n").length
  for (let n = 0; n < lines; n++) await press("{ArrowDown}")
  for (let n = 0; n < lines; n++) await press("{ArrowUp}")
  expect(changes).toBe(0)

  await press("{Control>}a{/Control}")
  const copied = await act(async () => {
    const clipboardData = new DataTransfer()
    content().dispatchEvent(new ClipboardEvent("copy", { clipboardData, bubbles: true, cancelable: true }))
    return clipboardData.getData("text/plain")
  })
  expect(copied).toBe(everything)
})

test("typing, undoing and redoing next to what is drawn changes only what was typed", async () => {
  await show(everything)
  await press("{Control>}{End}{/Control}")
  await press("!")
  expect(text).toBe(everything + "!")
  await press("{Control>}{Home}{/Control}")
  await press("x")
  expect(text).toBe("x" + everything + "!")
  await press("{Control>}z{/Control}{Control>}z{/Control}")
  expect(text).toBe(everything)
  await press("{Control>}y{/Control}")
  expect(text === everything + "!" || text === "x" + everything + "!").toBe(true)
})

test("a click ticks a task, Undo unticks it, and Enter goes on with the list", async () => {
  await show("- [ ] Two jumpers\n- [ ] Scarf")
  await page.getByRole("checkbox", { name: "Scarf" }).click()
  expect(text).toBe("- [ ] Two jumpers\n- [x] Scarf")
  await expect.element(page.getByRole("checkbox", { name: "Scarf" })).toHaveAttribute("aria-checked", "true")
  content().focus()
  await press("{Control>}z{/Control}")
  expect(text).toBe("- [ ] Two jumpers\n- [ ] Scarf")
  await press("{Control>}{End}{/Control}{Enter}Hat")
  expect(text).toBe("- [ ] Two jumpers\n- [ ] Scarf\n- [ ] Hat")
  await press("{Enter}{Enter}")
  expect(text.trimEnd()).toBe("- [ ] Two jumpers\n- [ ] Scarf\n- [ ] Hat")
})

test("a picture that couldn't be sent says so, and can be tried again without losing a word", async () => {
  const id = "01a29c91-3412-76ea-902d-431fd1e1770b"
  let tries = 0
  await show("Before after", {
    upload: async (file) => {
      if (++tries === 1) throw new Error("the disk is full")
      return { id, title: file.name, picture: true }
    },
  })
  await press("{Control>}{End}{/Control}")
  handle.current!.attach([new File(["x"], "Hallway plan.png", { type: "image/png" })])
  await expect.element(page.getByText("Hallway plan.png wasn’t added: the disk is full.")).toBeVisible()
  expect(changes).toBe(0)

  await press("{Control>}{Home}{/Control}")
  await press("Not ")
  expect(text).toBe("Not Before after")
  await page.getByRole("button", { name: "Try again" }).click()
  await expect.poll(() => text).toBe(`Not Before after\n\n![Hallway plan](arza:${id})`)
  expect(document.querySelector(".cm-sending")).toBeNull()
})

test("pictures added together stay in the order they were picked", async () => {
  const ids = ["01a29c91-3412-76ea-902d-431fd1e1770b", "01a29c91-3412-76ea-902d-431fd1e1770c", "01a29c91-3412-76ea-902d-431fd1e1770d"]
  await show("Before\n\nAfter", { upload: async (file) => ({ id: ids[Number(file.name[0])], title: file.name.slice(1), picture: true }) })
  await press("{Control>}{Home}{/Control}{End}")
  handle.current!.attach(["0one.png", "1two.png", "2three.png"].map((name) => new File(["x"], name, { type: "image/png" })))
  await expect.poll(() => text.match(/arza:/g)?.length).toBe(3)
  expect(text.split(/\n{2,}/)).toEqual(["Before", `![one](arza:${ids[0]})`, `![two](arza:${ids[1]})`, `![three](arza:${ids[2]})`, "After"])
})

test("a task ticked while a save is under way is saved next, on top of what was typed", async () => {
  const at = "2026-03-01T12:00:00Z"
  const body = "- [ ] Two jumpers\n- [ ] Scarf"
  let note: NoteEntity = {
    id: "01a29c91-3412-76ea-902d-431fd1e1770b",
    type: "note",
    title: "Packing",
    body,
    properties: {},
    version: 1,
    created_at: at,
    updated_at: at,
  }
  const saves: { body: unknown; land: () => void }[] = []
  const server: Server = {
    read: async () => note,
    save: (_id, change) =>
      new Promise((resolve) =>
        saves.push({
          body: change.body,
          land: () => resolve((note = { ...note, body: String(change.body), version: note.version + 1 })),
        }),
      ),
    explain: () => ({ failure: "passing", why: "" }),
  }
  const edits = new Edits(note.id, server, { put: () => true, clear: () => {} })
  edits.seen(note)
  await show(body, { onChange: (value) => edits.edit({ body: value }, { hold: true }) })
  await press("{Control>}{End}{/Control} and gloves")
  const saving = edits.flush()
  expect(edits.state.is).toBe("saving")

  await page.getByRole("checkbox", { name: "Two jumpers" }).click()
  saves[0].land()
  await saving
  void edits.flush()
  await expect.poll(() => saves.length).toBe(2)
  saves[1].land()
  await expect.poll(() => edits.unsaved).toBe(false)
  expect(saves.map((s) => s.body)).toEqual(["- [ ] Two jumpers\n- [ ] Scarf and gloves", "- [x] Two jumpers\n- [ ] Scarf and gloves"])
  expect(note.body).toBe(text)
})

test("a picture on another site is only fetched when somebody asks for it", async () => {
  await show("Look:\n\n![A cat](https://example.org/cat.png)\n\n| One |\n| --- |\n| ![A dog](https://example.org/dog.png) |\n")
  await expect.poll(() => document.querySelectorAll(".cm-outside").length).toBe(2)
  expect(content().textContent).toContain("A cat, from example.org")
  expect(document.querySelector(".cm-content img")).toBeNull()
  await page.getByRole("button", { name: "Show" }).first().click()
  await expect.poll(() => content().textContent).not.toContain("A cat, from example.org")
  expect(changes).toBe(0)
})

test("Ctrl with a click on a link's Open is left to the browser, which opens a tab behind this one", async () => {
  await show("[site](https://example.org/)")
  await press("{Control>}{Home}{/Control}{ArrowRight}")
  await expect.element(page.getByText("Open", { exact: true })).toBeVisible()
  const taken: boolean[] = []
  const see = (e: Event) => {
    taken.push(e.defaultPrevented)
    e.preventDefault()
  }
  document.addEventListener("click", see)
  document.querySelector(".cm-link-bubble a")?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, ctrlKey: true }))
  document.removeEventListener("click", see)
  expect(taken).toEqual([false])
})

test("a table grows by a column and a row and keeps the words around it", async () => {
  await show("Above\n\n| Bed | Year |\n| --- | --- |\n| Wall | Beans |\n\nBelow")
  await page.getByText("Beans").click()
  await page.getByRole("button", { name: "+ Column" }).click()
  await press("Peas{Tab}Shade")
  expect(text).toBe("Above\n\n| Bed | Year |  |\n| --- | --- | --- |\n| Wall | Beans | Peas |\n| Shade |  |  |\n\nBelow")
})

test("printing a long note prints its end too", async () => {
  await show(Array.from({ length: 2000 }, (_, n) => `Line ${n + 1}`).join("\n"))
  expect(content().textContent).not.toContain("Line 2000")
  window.dispatchEvent(new Event("beforeprint"))
  expect(content().textContent).toContain("Line 2000")
  window.dispatchEvent(new Event("afterprint"))
  await expect.poll(() => content().textContent).not.toContain("Line 2000")
})
