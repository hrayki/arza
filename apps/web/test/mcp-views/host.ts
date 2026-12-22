import { readFileSync } from "node:fs"
import { chromium, type Browser, type Page } from "playwright"
import { afterAll, afterEach, beforeAll, expect } from "vitest"

declare global {
  interface Window {
    toHost: (m: Message) => void
    toView: (m: object) => void
  }
}

type Message = { id?: number; method?: string; params?: Record<string, unknown>; result?: unknown; error?: { code: number } }
type Tools = Record<string, (args: never) => unknown>

const policy = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:"

const file = (name: string) => readFileSync(new URL(`../../../api/internal/mcpserver/views/${name}`, import.meta.url), "utf8")

const html = (view: string) =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${policy}"><style>${file("view.css")}${file(`${view}.css`)}</style></head><body><script>${file("bridge.js")}\n${file(`${view}.js`)}</script></body></html>`

const text = (value: unknown) => [{ type: "text", text: typeof value === "string" ? value : JSON.stringify(value) }]

export const silence = Symbol("the chat never answers")

let browser: Browser
const pages: Page[] = []
const broken: Error[] = []

beforeAll(async () => {
  browser = await chromium.launch()
})

afterEach(async () => {
  await Promise.all(pages.splice(0).map((p) => p.close()))
  expect(broken.splice(0)).toEqual([])
})

afterAll(() => browser.close())

export async function openView(
  name: "picker" | "series",
  tools: Tools = {},
  capabilities: object = { serverTools: {}, updateModelContext: {} },
) {
  const page = await browser.newPage({ viewport: { width: 720, height: 600 } })
  pages.push(page)
  page.setDefaultTimeout(5000)
  page.on("pageerror", (err) => broken.push(err))

  const calls: { name: string; arguments: unknown }[] = []
  const toldModel: string[] = []
  const replies = new Map<number, (m: Message) => void>()
  const post = (m: Message) => page.evaluate((message) => window.toView(message), { jsonrpc: "2.0", ...m })

  let initialized = () => {}
  const ready = new Promise<void>((resolve) => (initialized = resolve))
  await page.exposeFunction("toHost", async ({ id, method, params, ...answer }: Message) => {
    if (method === "ui/notifications/initialized") return initialized()
    if (id === undefined) return
    if (!method) return replies.get(id)?.(answer)
    if (method === "ui/initialize") return post({ id, result: { hostCapabilities: capabilities, hostContext: { theme: "light" } } })
    if (method === "ui/update-model-context") {
      toldModel.push((params as { content: { text: string }[] }).content[0].text)
      return post({ id, result: {} })
    }
    if (method !== "tools/call") return post({ id, error: { code: -32601 } })
    const call = params as { name: string; arguments: never }
    calls.push(call)
    try {
      const answer = tools[call.name](call.arguments)
      return answer === silence ? undefined : await post({ id, result: { content: text(answer) } })
    } catch (err) {
      return post({ id, result: { isError: true, content: text((err as Error).message) } })
    }
  })
  await page.evaluate((srcdoc) => {
    const frame = document.createElement("iframe")
    frame.sandbox.add("allow-scripts")
    frame.style.cssText = "width: 100%; height: 560px; border: 0"
    frame.srcdoc = srcdoc
    window.toView = (m) => frame.contentWindow!.postMessage(m, "*")
    window.addEventListener("message", (e) => {
      if (e.source === frame.contentWindow) window.toHost(e.data)
    })
    document.body.append(frame)
  }, html(name))
  await ready

  let nextId = 1000
  return {
    page,
    view: page.frameLocator("iframe").first(),
    calls,
    toldModel,
    asked: (args: object) => post({ method: "ui/notifications/tool-input", params: { arguments: args } }),
    answered: (value: unknown, meta?: object) =>
      post({ method: "ui/notifications/tool-result", params: { content: text(value), _meta: meta } }),
    failed: (why: string) => post({ method: "ui/notifications/tool-result", params: { isError: true, content: text(why) } }),
    stopped: () => post({ method: "ui/notifications/tool-cancelled", params: {} }),
    request: async (method: string) => {
      const id = nextId++
      const reply = new Promise<Message>((resolve) => replies.set(id, resolve))
      await post({ id, method })
      return reply
    },
  }
}
