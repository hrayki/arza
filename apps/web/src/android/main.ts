import "./older"
import { EditorView } from "@codemirror/view"
import "@/tokens.css"
import "@/article.css"
import type { Around } from "@/features/editor/around"
import { answered, ask, listen, tell } from "./bridge"
import { button, el, icon } from "./dom"
import type { About, Article, FromApp, LinkRow, Look, Opening } from "./messages"
import "./page.css"
import { noCopy, openReader } from "./reader"
import { fontsReady, rehearse } from "./ready"
import { openWords } from "./words"

Object.assign(EditorView, { EDIT_CONTEXT: false })

const around: Around = {
  find: (words) => ask({ is: "find", words }, (answer) => (answer.is === "found" ? answer.items : [])),
  look: (id) => ask({ is: "look up", id }, (answer) => (answer.is === "looked" && answer.known ? (answer.item ?? null) : undefined)),
  picture: (id) => `/picture/${id}`,
  outside: (address) => `/outside?address=${encodeURIComponent(address)}`,
  copy: (words) => tell({ is: "copy", words }),
  openEntity: (id) => tell({ is: "open item", id }),
  openWeb: (address) => tell({ is: "open address", address }),
  say: (problem) => tell({ is: "say", problem }),
}

const stillFor = 250

function row({ id, title, about, icon: drawing, color, own }: LinkRow, doc: number) {
  return el(
    "li",
    "",
    button("linked", () => tell({ is: "open item", id }), icon(drawing, color), el("span", "name", title), el("span", "quiet", about)),
    own &&
      labelled(
        button("small", () => tell({ is: "unlink", doc, id }), icon("Unlink")),
        `Unlink ${title}`,
      ),
  )
}

function labelled(made: HTMLElement, label: string) {
  made.setAttribute("aria-label", label)
  return made
}

function open(opening: Opening) {
  const { doc, article } = opening
  const where = el("div", "where")
  const facts = el("p", "facts")
  const links = el("div", "links")
  const next = el("div", "next")
  const page = el("main", article ? "article" : "note")

  let reader: ReturnType<typeof openReader> | undefined
  let showNotes = () => {}
  const words = openWords(opening, {
    around,
    look: article ? "box" : "page",
    placeholder: article ? "What you make of it. Type [[ to link something." : "Write here. Type [[ to link something.",
    onBody(body) {
      reader?.draw(body)
      if (body.trim()) showNotes()
    },
  })
  const begin = (stay = false) => reader?.start({ stay })
  let fill: (now: Article) => void = () => {}

  if (article) {
    const draw = (now: Article) => {
      if (now.html) reader = openReader(doc, now, { body: words.words, rewrite: words.rewrite })
      return reader?.box ?? noCopy(doc, now)
    }
    const copy = draw(article)
    const notes = el("section", "own-notes", el("h2", "", "Your notes"), words.place)
    const write = button(
      "offer",
      () => {
        showNotes()
        words.editor.view.focus()
      },
      icon("Pencil"),
      "Write a note",
    )
    showNotes = () => {
      if (!notes.hidden) return
      write.remove()
      notes.hidden = false
      words.editor.view.requestMeasure()
    }
    notes.hidden = !opening.body.trim()
    fill = (now) => {
      if (reader || !now.html) return
      const typing = [words.field, words.place].find((part) => part.contains(document.activeElement))
      const was = typing?.getBoundingClientRect().top ?? 0
      copy.replaceWith(draw(now))
      if (typing) scrollBy(0, typing.getBoundingClientRect().top - was)
      begin(typing !== undefined)
    }
    page.append(words.field, facts, copy, next, notes)
    if (notes.hidden) page.append(write)
  } else page.append(where, words.field, words.place)
  page.append(links)

  document.body.replaceChildren(page)
  words.fit()
  if (opening.focus) focus(opening.focus)
  scrollTo(0, 0)
  begin()
  const { place } = opening
  if (place) {
    const most = words.editor.view.state.doc.length
    words.editor.view.dispatch({ selection: { anchor: Math.min(place.from, most), head: Math.min(place.to, most) } })
    if (!reader) scrollTo(0, place.top)
  }

  let waiting = 0
  const remember = () => {
    clearTimeout(waiting)
    waiting = window.setTimeout(() => {
      const { from, to } = words.editor.view.state.selection.main
      tell({ is: "place", doc, top: Math.round(scrollY), from, to })
    }, stillFor)
  }
  addEventListener("scroll", remember, { passive: true })
  document.addEventListener("selectionchange", remember)

  function focus(on: "title" | "body") {
    if (on === "title") {
      words.field.focus()
      words.field.setSelectionRange(words.field.value.length, words.field.value.length)
    } else words.editor.view.focus()
  }

  function describe({ folders, marks, facts: says, over, next: following, linked, mentions }: About) {
    where.replaceChildren(
      ...folders.flatMap(({ id, title }, n) => [
        ...(n > 0 ? [icon("ChevronRight")] : []),
        button("folder", () => tell({ is: "open folder", id }), title),
      ]),
      ...marks.map((mark) => el("span", "mark", icon(mark.icon), mark.says)),
    )
    where.hidden = folders.length + marks.length === 0
    facts.textContent = says
    facts.hidden = !says
    next.replaceChildren(
      ...(over ? [] : [button("main", () => tell({ is: "finish", doc }), icon("Check"), "Mark read")]),
      ...(following
        ? [
            button(
              "following",
              () => tell({ is: "next", id: following.id }),
              el("span", "quiet", "Next:"),
              el("span", "name", following.title),
              el("span", "quiet", following.length),
              icon("ArrowRight"),
            ),
          ]
        : []),
    )
    const add = () => button("offer", () => tell({ is: "link", doc }), icon("Link2"), "Link something")
    const list = (title: string, rows: LinkRow[], action?: HTMLElement) =>
      el("section", "", el("div", "head", el("h2", "", title), action), el("ul", "", ...rows.map((r) => row(r, doc))))
    links.replaceChildren(
      ...(linked.length ? [list("Linked", linked, add())] : [add()]),
      ...(mentions.length ? [list("Mentioned in", mentions)] : []),
    )
  }

  return {
    doc,
    words,
    fill,
    showNotes,
    reader: () => reader,
    focus,
    describe,
    close() {
      removeEventListener("scroll", remember)
      document.removeEventListener("selectionchange", remember)
      clearTimeout(waiting)
      reader?.close()
      words.close()
      document.body.replaceChildren()
      tell({ is: "closed", doc })
    },
  }
}

let shown: ReturnType<typeof open> | undefined

function reveal() {
  const view = shown?.words.editor.view
  if (view?.hasFocus) view.dispatch({ effects: EditorView.scrollIntoView(view.state.selection.main.head, { y: "nearest", yMargin: 56 }) })
}

const painted = (then: () => void) => requestAnimationFrame(() => requestAnimationFrame(then))

function dress({ dark, wide, explored, scale, titleScale, below }: Look) {
  const { style, classList } = document.documentElement
  classList.toggle("dark", dark)
  classList.toggle("wide", wide)
  classList.toggle("explored", explored)
  style.setProperty("--scale", String(scale))
  style.setProperty("--title-scale", String(titleScale))
  style.setProperty("--below", `${below}px`)
}

function hear(message: FromApp) {
  if (message.is === "look") return dress(message)
  if (message.is === "found" || message.is === "looked") return answered(message)
  if (message.is === "open") {
    shown?.close()
    shown = undefined
    try {
      shown = open(message)
    } catch (why) {
      console.error(why)
      return tell({ is: "broken", doc: message.doc })
    }
    return void fontsReady.then(() => tell({ is: "drawn", doc: message.doc }))
  }
  if (!shown || shown.doc !== message.doc) {
    if (message.is === "close") tell({ is: "closed", doc: message.doc })
    return
  }
  const { words } = shown
  switch (message.is) {
    case "close":
      shown.close()
      shown = undefined
      return
    case "words":
      return words.replace(message)
    case "heard":
      return words.heard(message.seq)
    case "about":
      return shown.describe(message)
    case "insert":
      words.editor.insert(message.what)
      return painted(reveal)
    case "undo":
      return void words.editor.undo()
    case "redo":
      return void words.editor.redo()
    case "rest":
      return document.activeElement instanceof HTMLElement ? document.activeElement.blur() : undefined
    case "focus":
      return shown.focus(message.on)
    case "attach":
      shown.showNotes()
      return words.attach(message.files)
    case "sent":
      return words.sent(message.key, message.fraction)
    case "attached":
      return words.attached(message.key, message)
    case "failed":
      return words.failed(message.key, message.why)
    case "highlight":
      return shown.reader()?.highlight()
    case "article":
      return shown.reader()?.look(message.look)
    case "copy":
      return shown.fill(message.article)
    case "go":
      return shown.reader()?.readElsewhere(message.to)
  }
}

let height = innerHeight
addEventListener("resize", () => {
  const smaller = innerHeight < height
  height = innerHeight
  if (smaller) reveal()
})

listen(hear)
tell({ is: "ready" })
setTimeout(() => void rehearse(around, () => shown !== undefined), 50)
