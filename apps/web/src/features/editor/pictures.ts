import { type EditorState, StateEffect, StateField } from "@codemirror/state"
import { type EditorView, WidgetType } from "@codemirror/view"
import type { SyntaxNode } from "@lezer/common"
import { aroundOf } from "./around"
import { arzaId } from "./link-targets"

export type PictureSource = { src: string; alt: string; id?: string; from?: string }

const lost = StateEffect.define<string>()
const showOutside = StateEffect.define<null>()

type Pictures = { lost: ReadonlySet<string>; outside: boolean }

export const pictures = StateField.define<Pictures>({
  create: () => ({ lost: new Set(), outside: false }),
  update(value, tr) {
    for (const e of tr.effects) {
      if (e.is(lost)) value = { ...value, lost: new Set([...value.lost, e.value]) }
      if (e.is(showOutside)) value = { ...value, outside: true }
    }
    return value
  },
})

export function pictureSource(state: EditorState, node: SyntaxNode): PictureSource | null {
  const url = node.getChild("URL")
  if (!url) return null
  const href = state.sliceDoc(url.from, url.to).trim()
  const id = arzaId(href)
  const { picture, outside } = aroundOf(state)
  const src = id ? picture(id) : /^https:\/\//i.test(href) && URL.canParse(href) ? outside(href) : null
  const known = state.field(pictures, false)
  if (!src || known?.lost.has(src)) return null
  const alt = state.sliceDoc(node.from + 2, node.getChildren("LinkMark")[1]?.from ?? node.from + 2)
  return { src, alt, id, from: id || known?.outside ? undefined : new URL(href).host }
}

const sizes = new Map<string, { width: number; height: number }>()

function askFirst(picture: PictureSource, view: EditorView): HTMLElement {
  const el = document.createElement("span")
  el.className = "cm-outside"
  const says = document.createElement("span")
  says.textContent = `${picture.alt || "A picture"}, from ${picture.from}`
  const show = document.createElement("button")
  show.type = "button"
  show.textContent = "Show"
  show.title = "Pictures from other sites are fetched only when you ask, because fetching one tells the site"
  show.addEventListener("mousedown", (e) => e.preventDefault())
  show.addEventListener("click", (e) => {
    e.preventDefault()
    view.dispatch({ effects: showOutside.of(null) })
    if (el.isConnected) el.replaceWith(pictureElement(picture, view))
  })
  el.append(says, show)
  return el
}

export function pictureElement(picture: PictureSource, view: EditorView): HTMLElement {
  const { src, alt, from } = picture
  if (from && !view.state.field(pictures).outside) return askFirst(picture, view)
  const img = document.createElement("img")
  img.className = "cm-picture"
  img.alt = alt
  img.decoding = "async"
  img.referrerPolicy = "no-referrer"
  img.draggable = false
  const size = sizes.get(src)
  if (size) {
    img.width = size.width
    img.height = size.height
  }
  img.addEventListener("load", () => {
    if (!sizes.has(src)) sizes.set(src, { width: img.naturalWidth, height: img.naturalHeight })
    view.requestMeasure()
  })
  img.addEventListener("error", () => {
    if (view.dom.isConnected) view.dispatch({ effects: lost.of(src) })
  })
  img.src = src
  return img
}

export class PictureWidget extends WidgetType {
  constructor(
    readonly picture: PictureSource,
    readonly block: boolean,
  ) {
    super()
  }
  eq(other: PictureWidget) {
    const { src, alt, from } = this.picture
    return other.picture.src === src && other.picture.alt === alt && other.picture.from === from && other.block === this.block
  }
  get estimatedHeight() {
    if (this.picture.from) return this.block ? 60 : -1
    const size = sizes.get(this.picture.src)
    return this.block ? Math.min(size?.height ?? 320, 480) : -1
  }
  toDOM(view: EditorView) {
    const img = pictureElement(this.picture, view)
    if (!this.block) return img
    const figure = document.createElement("div")
    figure.className = "cm-figure"
    figure.append(img)
    return figure
  }
  ignoreEvent() {
    return false
  }
}
