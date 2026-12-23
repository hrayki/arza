import { type Extension, StateField } from "@codemirror/state"
import { EditorView, showTooltip, type Tooltip } from "@codemirror/view"
import { type Around, aroundOf } from "./around"
import { isFocused } from "./focus"
import { arzaId, type FoundLink, linkAt, webHref } from "./link-targets"

const arzaPage = (id: string) => `/open/${id}`

const isPlain = (e: MouseEvent) => e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey

function bubbleOf(link: FoundLink, { openEntity, openWeb }: Around): Tooltip | null {
  const id = arzaId(link.href)
  const web = id ? null : webHref(link.href)
  if (!id && !web) return null
  return {
    pos: link.from,
    above: true,
    create: () => {
      const dom = document.createElement("div")
      dom.className = "cm-link-bubble"
      dom.addEventListener("mousedown", (e) => e.preventDefault())
      const a = document.createElement("a")
      a.textContent = "Open"
      dom.append(a)
      if (id) {
        a.href = arzaPage(id)
        a.addEventListener("click", (e) => {
          if (!isPlain(e)) return
          e.preventDefault()
          openEntity(id)
        })
      } else {
        a.href = web!
        a.target = "_blank"
        a.rel = "noopener noreferrer"
        a.addEventListener("click", (e) => {
          if (!isPlain(e)) return
          e.preventDefault()
          openWeb(web!)
        })
        const where = document.createElement("span")
        where.textContent = web!.replace(/^(https?:\/\/(www\.)?|mailto:|tel:)/i, "").replace(/\/$/, "")
        dom.append(where)
      }
      return { dom }
    },
  }
}

const linkBubble: Extension = StateField.define<{ key: string; tooltip: Tooltip | null }>({
  create: () => ({ key: "", tooltip: null }),
  update(prev, tr) {
    const sel = tr.state.selection.main
    const link = isFocused(tr.state) && sel.empty ? linkAt(tr.state, sel.head) : null
    const key = link ? `${link.from}:${link.href}` : ""
    if (key === prev.key) return prev
    return { key, tooltip: link ? bubbleOf(link, aroundOf(tr.state)) : null }
  },
  provide: (f) => showTooltip.from(f, (v) => v.tooltip),
})

export function followLink(view: EditorView): boolean {
  const link = linkAt(view.state, view.state.selection.main.head)
  if (!link) return false
  const id = arzaId(link.href)
  const web = id ? null : webHref(link.href)
  const { openEntity, openWeb } = aroundOf(view.state)
  if (id) openEntity(id)
  else if (web) openWeb(web)
  return Boolean(id || web)
}

export function links(): Extension {
  const editLink = (view: EditorView, el: HTMLElement) => {
    const at = view.posAtDOM(el)
    const m = /^\[([^\]\n]*)\]\(arza:/.exec(view.state.sliceDoc(at, at + 2000))
    if (!m) return
    view.focus()
    view.dispatch({ selection: { anchor: at + 1 + m[1].length }, scrollIntoView: true })
  }

  let press: { timer: number; x: number; y: number; el: HTMLElement } | null = null
  let pressed = false
  let swallowUntil = 0
  let middle = false
  const cancelPress = () => {
    if (press) window.clearTimeout(press.timer)
    press = null
  }
  const widgetOf = (target: EventTarget | null) => (target instanceof Element ? target.closest<HTMLElement>("[data-arza-id]") : null)

  const events = EditorView.domEventHandlers({
    mousedown(event, view) {
      if (event.button !== 0 && event.button !== 1) return false
      const tab = event.button === 1 || event.metaKey || event.ctrlKey
      const widget = widgetOf(event.target)
      if (pressed || Date.now() < swallowUntil) {
        pressed = false
        swallowUntil = 0
        event.preventDefault()
        return true
      }
      if (widget) {
        if (event.altKey && !tab) {
          event.preventDefault()
          editLink(view, widget)
          return true
        }
        event.preventDefault()
        middle = event.button === 1
        const { openEntity, openWeb } = aroundOf(view.state)
        if (tab) openWeb(arzaPage(widget.dataset.arzaId!))
        else openEntity(widget.dataset.arzaId!)
        return true
      }
      if (!tab) return false
      const pos = view.posAtCoords({ x: event.clientX, y: event.clientY })
      if (pos == null) return false
      const link = linkAt(view.state, pos)
      if (!link || pos < link.from || pos > link.to) return false
      const edge = pos === link.to ? view.coordsAtPos(pos, -1) : null
      if (edge && event.clientX > edge.right + 2) return false
      const id = arzaId(link.href)
      const href = id ? arzaPage(id) : webHref(link.href)
      if (!href) return false
      event.preventDefault()
      middle = event.button === 1
      aroundOf(view.state).openWeb(href)
      return true
    },
    mouseup(event) {
      if (event.button !== 1 || !middle) return false
      event.preventDefault()
      return true
    },
    auxclick(event) {
      if (event.button !== 1 || !middle) return false
      middle = false
      event.preventDefault()
      return true
    },
    touchstart(event, view) {
      cancelPress()
      const el = widgetOf(event.target)
      if (!el || event.touches.length !== 1) return false
      const t = event.touches[0]
      press = {
        el,
        x: t.clientX,
        y: t.clientY,
        timer: window.setTimeout(() => {
          press = null
          pressed = true
          editLink(view, el)
        }, 500),
      }
      return false
    },
    touchmove(event) {
      const t = event.touches[0]
      if (press && t && Math.hypot(t.clientX - press.x, t.clientY - press.y) > 10) cancelPress()
      return false
    },
    touchend(event) {
      cancelPress()
      if (!pressed) return false
      pressed = false
      swallowUntil = Date.now() + 800
      event.preventDefault()
      return true
    },
    touchcancel() {
      cancelPress()
      return false
    },
    contextmenu(event, view) {
      const el = widgetOf(event.target)
      if (!el || (!press && !pressed)) return false
      event.preventDefault()
      if (press) {
        cancelPress()
        pressed = true
        editLink(view, el)
      }
      return true
    },
  })

  return [events, linkBubble]
}
