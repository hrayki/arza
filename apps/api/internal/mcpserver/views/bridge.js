"use strict"

const host = (() => {
  let nextId = 1
  const pending = new Map()
  const handlers = new Map()
  let capabilities = {}

  const post = (message) => window.parent.postMessage({ jsonrpc: "2.0", ...message }, "*")

  window.addEventListener("message", (event) => {
    if (event.source !== window.parent) return
    const m = event.data
    if (!m || m.jsonrpc !== "2.0") return
    if (m.method === undefined && pending.has(m.id)) {
      const { resolve, reject } = pending.get(m.id)
      pending.delete(m.id)
      if (m.error) reject(new Error(m.error.message || "The request failed."))
      else resolve(m.result)
      return
    }
    if (typeof m.method !== "string") return
    if (m.id !== undefined) {
      if (m.method === "ui/resource-teardown") giveUp()
      if (m.method === "ping" || m.method === "ui/resource-teardown") post({ id: m.id, result: {} })
      else post({ id: m.id, error: { code: -32601, message: "Method not found" } })
      return
    }
    if (m.method === "ui/notifications/host-context-changed") applyContext(m.params || {})
    const handler = handlers.get(m.method)
    if (handler) handler(m.params || {})
  })

  function request(method, params, seconds) {
    const id = nextId++
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        pending.delete(id)
        post({ method: "notifications/cancelled", params: { requestId: id, reason: "No answer in time" } })
        reject(new Error("There was no answer. Look in Arza whether it went through before you try again."))
      }, seconds * 1000)
      const settle = (done) => (value) => {
        clearTimeout(timer)
        done(value)
      }
      pending.set(id, { resolve: settle(resolve), reject: settle(reject) })
      post({ id, method, params })
    })
  }

  function giveUp() {
    const waiting = [...pending.values()]
    pending.clear()
    for (const { reject } of waiting) reject(new Error("The chat closed this view before Arza answered."))
  }

  function applyContext(ctx) {
    const root = document.documentElement
    if (ctx.theme === "dark" || ctx.theme === "light") {
      root.classList.toggle("dark", ctx.theme === "dark")
      root.dataset.theme = ctx.theme
    }
    const vars = (ctx.styles && ctx.styles.variables) || {}
    for (const [key, value] of Object.entries(vars)) {
      if (key.startsWith("--") && typeof value === "string") root.style.setProperty(key, value)
    }
    const dims = ctx.containerDimensions
    if (dims) {
      const limit = dims.height || dims.maxHeight
      if (limit) root.style.setProperty("--frame-max", `${limit}px`)
      root.classList.toggle("fixed-height", Boolean(dims.height))
    }
  }

  function followSize() {
    let last = ""
    let queued = false
    const send = () => {
      if (queued) return
      queued = true
      requestAnimationFrame(() => {
        queued = false
        const html = document.documentElement
        const before = html.style.height
        html.style.height = "max-content"
        const height = Math.ceil(html.getBoundingClientRect().height)
        html.style.height = before
        const width = Math.ceil(window.innerWidth)
        if (`${width}x${height}` === last) return
        last = `${width}x${height}`
        post({ method: "ui/notifications/size-changed", params: { width, height } })
      })
    }
    send()
    const observer = new ResizeObserver(send)
    observer.observe(document.documentElement)
    observer.observe(document.body)
  }

  async function connect(name) {
    const dark = window.matchMedia("(prefers-color-scheme: dark)")
    document.documentElement.classList.toggle("dark", dark.matches)
    if (window.parent === window) throw new Error("This view opens inside a chat that shows apps.")
    const init = await request(
      "ui/initialize",
      { appInfo: { name, version: "1" }, appCapabilities: { availableDisplayModes: ["inline"] }, protocolVersion: "2026-01-26" },
      30,
    )
    capabilities = (init && init.hostCapabilities) || {}
    applyContext((init && init.hostContext) || {})
    post({ method: "ui/notifications/initialized", params: {} })
    followSize()
  }

  async function callTool(name, args) {
    if (!capabilities.serverTools) throw new Error("This chat doesn't let apps reach Arza.")
    const result = await request("tools/call", { name, arguments: args }, 180)
    const text = textOf(result)
    if (result && result.isError) throw new Error(text || "Arza couldn't do that.")
    return text
  }

  function tellModel(text) {
    if (!capabilities.updateModelContext) return
    request("ui/update-model-context", { content: [{ type: "text", text }] }, 30).catch(() => {})
  }

  return {
    connect,
    callTool,
    tellModel,
    on: (method, handler) => handlers.set(method, handler),
  }
})()

function textOf(result) {
  const parts = (result && Array.isArray(result.content) && result.content) || []
  return parts
    .filter((c) => c && c.type === "text" && typeof c.text === "string")
    .map((c) => c.text)
    .join("\n")
}

function parseJSON(text) {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

function rowsOf(text) {
  const answer = parseJSON(text)
  return answer && Array.isArray(answer.items) ? answer.items.filter((r) => r && typeof r === "object") : null
}

const unclear = "Arza answered in a way this view doesn't understand."

function str(value) {
  return typeof value === "string" ? value : typeof value === "number" ? String(value) : ""
}

function h(tag, props, ...children) {
  const el = document.createElement(tag)
  for (const [key, value] of Object.entries(props || {})) {
    if (value === undefined || value === null || value === false) continue
    if (key === "off") el.setAttribute("aria-disabled", "true")
    else if (key.startsWith("on") && props.off) continue
    else if (key === "class") el.className = value
    else if (key === "text") el.textContent = value
    else if (key.startsWith("on")) el.addEventListener(key.slice(2), value)
    else if (key in el && key !== "list") el[key] = value
    else el.setAttribute(key, value === true ? "" : String(value))
  }
  for (const child of children.flat()) {
    if (child === undefined || child === null || child === false) continue
    el.append(child instanceof Node ? child : document.createTextNode(String(child)))
  }
  return el
}

const kinds = {
  movie: { one: "movie", many: "movies", statuses: ["Want to watch", "Watching", "Watched", "Stopped"] },
  show: { one: "show", many: "shows", statuses: ["Want to watch", "Watching", "Finished", "Stopped"] },
  book: { one: "book", many: "books", statuses: ["Want to read", "Reading", "Read", "Stopped"] },
  game: { one: "game", many: "games", statuses: ["Want to play", "Playing", "Played", "Stopped"] },
  podcast: { one: "podcast", many: "podcasts", statuses: ["Want to listen", "Listening", "Caught up", "Stopped"] },
  article: { one: "article", many: "articles", statuses: ["Read later", "Reading", "Read", "Archived"] },
}
const statusIds = ["want", "in_progress", "done", "dropped"]

function kindOf(kind) {
  return kinds[kind] || { one: "title", many: "titles", statuses: kinds.movie.statuses }
}

function statusLabel(kind, status) {
  const i = statusIds.indexOf(status)
  return i < 0 ? "" : kindOf(kind).statuses[i]
}

function plural(n, kind) {
  const k = kindOf(kind)
  return `${n} ${n === 1 ? k.one : k.many}`
}

const pigments = ["#a8506a", "#b8862b", "#3e6a9e", "#5b7a57", "#2a241e", "#b93e27", "#66023c", "#6e4a1e"]

function smallCover(src) {
  return src.replace(/^(https:\/\/covers\.openlibrary\.org\/b\/id\/\d+)-L\.jpg$/, "$1-M.jpg")
}

function cover(src, title, kind) {
  let n = 0
  for (const c of title) n = (n * 31 + c.charCodeAt(0)) >>> 0
  const el = h(
    "div",
    {
      class: `cover motif-${(n >>> 3) % 3}${kind === "podcast" ? " square" : ""}${kind === "book" ? " book" : ""}`,
      "aria-hidden": "true",
    },
    h("span", { class: "made", text: title }),
  )
  el.style.background = pigments[n % pigments.length]
  const url = str(src)
  if (/^(https:|data:image\/)/.test(url)) {
    const img = h("img", { alt: "", loading: "lazy", decoding: "async", referrerPolicy: "no-referrer" })
    img.addEventListener("load", () => el.classList.add("pictured"))
    img.addEventListener("error", () => img.remove())
    img.src = smallCover(url)
    el.append(img)
  }
  return el
}

function seriesText(series) {
  if (!series || typeof series !== "object") return ""
  const name = str(series.name)
  const pos = str(series.position)
  return name && pos ? `${name} #${pos}` : name
}

function readOnlyText(what) {
  return `This connection can only read your library, so ${what} from here. Use Arza, or connect with access that can make changes.`
}

function friendly(err, what) {
  const text = err instanceof Error ? err.message : String(err)
  return /\bforbidden\b/i.test(text) ? readOnlyText(what) : sentence(text)
}

function sentence(text) {
  const plain = text.replace(/^[a-z_]+(\.[a-z_]+)*: /, "")
  return plain.charAt(0).toUpperCase() + plain.slice(1)
}

function redraw(root, render) {
  const active = document.activeElement
  const key = active && root.contains(active) ? active.getAttribute("data-key") : undefined
  const body = root.querySelector(".body")
  const scrolled = body ? body.scrollTop : 0
  render()
  if (scrolled) root.querySelector(".body").scrollTop = scrolled
  if (key) (root.querySelector(`[data-key="${CSS.escape(key)}"]`) || root).focus({ preventScroll: true })
}
