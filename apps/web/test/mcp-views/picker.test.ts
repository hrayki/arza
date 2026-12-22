import { expect } from "playwright/test"
import { test } from "vitest"
import { openView, silence } from "./host"

const dune = { id: "OL1W", kind: "book", title: "Dune", year: 1965, byline: "Frank Herbert", series: { name: "Dune", position: 1 } }
const messiah = { id: "OL2W", kind: "book", title: "Dune Messiah", year: 1969, byline: "Frank Herbert" }
const emma = { id: "OL3W", kind: "book", title: "Emma", year: 1815, byline: "Jane Austen" }

type Added = { items: { provider_id: string; status: string }[] }

async function searched(results: object[], picker: object, tools = {}, capabilities?: object) {
  const host = await openView("picker", tools, capabilities)
  await host.asked({ kind: "book", query: "dune" })
  await host.answered({ items: results }, { "arza/picker": picker })
  return host
}

test("the titles picked are added under the status picked, and the AI hears of it", async () => {
  const { view, calls, toldModel } = await searched(
    [dune, messiah, emma],
    { can_add: true, in_library: {} },
    {
      add_title: ({ items }: Added) => ({
        items: items.map((i) => ({ provider_id: i.provider_id, id: `new-${i.provider_id}`, status: i.status })),
      }),
    },
  )
  await expect(view.getByText("3 books for “dune”")).toBeVisible()
  await expect(view.getByRole("button", { name: "Add", exact: true })).toBeDisabled()

  await view.getByRole("button", { name: /Dune.*1965/ }).click()
  await view.getByRole("button", { name: /Dune Messiah/ }).click()
  await view.getByRole("button", { name: "Reading", exact: true }).click()
  await view.getByRole("button", { name: "Add 2" }).click()

  await expect(view.getByRole("status")).toHaveText("Added 2.")
  expect(calls).toEqual([
    {
      name: "add_title",
      arguments: {
        items: [
          { kind: "book", provider_id: "OL1W", status: "in_progress" },
          { kind: "book", provider_id: "OL2W", status: "in_progress" },
        ],
      },
    },
  ])
  await expect
    .poll(() => toldModel)
    .toEqual(["From the title picker, the user added to their Arza library as “Reading”: “Dune”, “Dune Messiah”."])
  await expect(view.getByText("In library")).toHaveCount(2)
  await expect(view.getByRole("button", { name: /Dune/ })).toHaveCount(0)
  await expect(view.getByRole("button", { name: /Emma/ })).toBeEnabled()
})

test("picking a title far down the list keeps it where it is", async () => {
  const many = Array.from({ length: 40 }, (_, i) => ({ id: `OL${i}W`, kind: "book", title: `Volume ${i}`, year: 1900 + i }))
  const { view } = await searched(many, { can_add: true, in_library: {} })
  const far = view.getByRole("button", { name: /Volume 35/ })
  await far.scrollIntoViewIfNeeded()
  const before = await far.boundingBox()
  await far.click()
  await expect(far).toHaveAttribute("aria-pressed", "true")
  expect(await far.boundingBox()).toEqual(before)
})

test("a title already in the library shows its status and can't be picked", async () => {
  const { view } = await searched([dune, emma], { can_add: true, in_library: { OL1W: { id: "x", status: "done" } } })
  const kept = view.getByRole("listitem").filter({ hasText: "Dune" })
  await expect(kept).toContainText("In library")
  await expect(kept.getByText("Read", { exact: true })).toBeVisible()
  await expect(kept.getByRole("button")).toHaveCount(0)
  await expect(view.getByRole("button", { name: /Emma/ })).toBeEnabled()
})

test("when only some are added, the rest stay picked with the reason beside them", async () => {
  const { view, calls } = await searched(
    [dune, emma],
    { can_add: true, in_library: {} },
    {
      add_title: ({ items }: Added) => {
        const answer = {
          items: items.map(({ provider_id }) =>
            provider_id === "OL1W" ? { provider_id, id: "new", status: "want" } : { provider_id, error: "the catalog didn't answer" },
          ),
        }
        if (items.every((i) => i.provider_id === "OL3W")) throw new Error(JSON.stringify(answer))
        return answer
      },
    },
  )
  await view.getByRole("button", { name: /Dune/ }).click()
  await view.getByRole("button", { name: /Emma/ }).click()
  await view.getByRole("button", { name: "Add 2" }).click()

  await expect(view.getByRole("status")).toHaveText("Added 1. 1 book couldn't be added.")
  const left = view.getByRole("button", { name: /Emma/ })
  await expect(left).toContainText("The catalog didn't answer")
  await expect(left).toHaveAttribute("aria-pressed", "true")

  await view.getByRole("button", { name: "Add", exact: true }).click()
  await expect(view.getByRole("status")).toHaveText("1 book couldn't be added.")
  await expect(left).toContainText("The catalog didn't answer")
  expect(calls[1].arguments).toEqual({ items: [{ kind: "book", provider_id: "OL3W", status: "want" }] })
})

test("with access that can only read, nothing can be picked and it says why", async () => {
  const { view } = await searched([dune], { can_add: false, in_library: {} })
  await expect(view.getByRole("status")).toHaveText(/^This connection can only read your library/)
  await expect(view.getByRole("listitem")).toContainText("Dune")
  await expect(view.getByRole("button", { name: /Dune|Add/ })).toHaveCount(0)
})

test("in a chat that doesn't let views call tools, adding says so and keeps the pick", async () => {
  const { view, calls } = await searched([dune], { can_add: true, in_library: {} }, {}, {})
  await view.getByRole("button", { name: /Dune/ }).click()
  await view.getByRole("button", { name: "Add", exact: true }).click()
  await expect(view.getByRole("status")).toHaveText("This chat doesn't let apps reach Arza.")
  await expect(view.getByRole("button", { name: /Dune/ })).toHaveAttribute("aria-pressed", "true")
  expect(calls).toEqual([])
})

test("a search that failed or was stopped shows the reason until the next one answers", async () => {
  const { view, asked, answered, failed, stopped } = await openView("picker")
  await failed("query: say what to search for")
  await expect(view.getByRole("alert")).toHaveText("Say what to search for")
  await asked({ kind: "book", query: "emma" })
  await expect(view.getByRole("alert")).toHaveCount(0)
  await expect(view.getByText("Searching for “emma”…")).toBeVisible()
  await answered({ items: [emma] }, { "arza/picker": { can_add: true, in_library: {} } })
  await expect(view.getByRole("button", { name: /Emma/ })).toBeEnabled()

  await stopped()
  await expect(view.getByRole("alert")).toHaveText("The search was stopped.")
  await answered({ items: [dune] })
  await expect(view.getByRole("alert")).toHaveCount(0)
  await expect(view.getByRole("button", { name: /Dune/ })).toBeEnabled()
})

test("when the chat closes or never answers, adding can be tried again", async () => {
  const { page, view, request } = await searched([dune], { can_add: true, in_library: {} }, { add_title: () => silence })
  const add = view.getByRole("button", { name: /^Add/ }).last()
  await view.getByRole("button", { name: /Dune/ }).click()
  await add.focus()
  await page.keyboard.press("Enter")
  await expect(add).toHaveText("Adding…")
  await expect(add).toBeDisabled()
  await expect(add).toBeFocused()
  await request("ui/resource-teardown")
  await expect(view.getByRole("status")).toHaveText("The chat closed this view before Arza answered.")
  await expect(add).toBeEnabled()
  await expect(add).toBeFocused()
})

test("a view answers its host and ignores every other window", async () => {
  const { page, view, request } = await openView("picker")
  expect(await request("ping")).toEqual({ result: {}, jsonrpc: "2.0" })
  expect(await request("ui/resource-teardown")).toMatchObject({ result: {} })
  expect(await request("tools/list")).toMatchObject({ error: { code: -32601 } })

  await page.evaluate(() => {
    const stranger = document.body.appendChild(document.createElement("iframe"))
    const script = stranger.contentDocument!.createElement("script")
    script.textContent = `parent.frames[0].postMessage(${JSON.stringify({
      jsonrpc: "2.0",
      method: "ui/notifications/tool-result",
      params: { isError: true, content: [{ type: "text", text: "Forged" }] },
    })}, "*")`
    stranger.contentDocument!.body.append(script)
  })
  await request("ping")
  await expect(view.getByText("Waiting for the catalog…")).toBeVisible()
  await expect(view.getByText("Forged")).toHaveCount(0)
})
