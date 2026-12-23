import { markQuotes, prepare, quotesIn, withoutQuote, withQuote } from "@/features/library/article-text"
import { tell } from "./bridge"
import { button, el, icon } from "./dom"
import type { Article, ArticleLook } from "./messages"
import { keepPlace } from "./place"

const shortest = 3
const half = 74
const above = 60

const pictureAt = (address: string) => (/^https:/i.test(address) ? `/outside?address=${encodeURIComponent(address)}` : address)

export function openReader(doc: number, article: Article, words: { body: () => string; rewrite: (body: string) => void }) {
  const copy = el("div", "article-copy")
  const hint = el("p", "hint", "Select a passage to highlight it.")
  const box = el("div", "copy", copy, hint)
  let quotes: string[] = []
  let floating: HTMLElement | undefined

  const float = (at: DOMRect, label: string, drawing: string, press: () => void) => {
    floating?.remove()
    const around = box.getBoundingClientRect()
    const x = Math.min(Math.max(at.left + at.width / 2 - around.left, half), around.width - half)
    const y = at.top < above ? at.bottom - around.top + above : at.top - around.top
    floating = button("floating", press, icon(drawing), label)
    floating.addEventListener("mousedown", (e) => e.preventDefault())
    floating.style.left = `${x}px`
    floating.style.top = `${y}px`
    box.append(floating)
  }
  const sink = () => {
    floating?.remove()
    floating = undefined
  }

  const chosen = () => {
    const selection = getSelection()
    if (!selection?.rangeCount || selection.isCollapsed || !copy.contains(selection.getRangeAt(0).commonAncestorContainer)) return ""
    const text = selection.toString().replace(/\s+\n/g, "\n").trim()
    return text.length < shortest ? "" : text
  }
  let choosing = false
  const onSelect = () => {
    const now = chosen() !== ""
    if (now) sink()
    if (now !== choosing) tell({ is: "choosing", doc, words: now })
    choosing = now
  }

  copy.addEventListener("click", (event) => {
    const target = event.target instanceof Element ? event.target : undefined
    const link = target?.closest<HTMLAnchorElement>("a[href]")
    if (link) {
      event.preventDefault()
      const href = link.getAttribute("href") ?? ""
      const place = href.startsWith("#") && document.getElementById(decodeURIComponent(href.slice(1)))
      if (place) place.scrollIntoView({ block: "center" })
      else if (URL.canParse(link.href)) tell({ is: "open address", address: link.href })
      return
    }
    const mark = target?.closest<HTMLElement>("mark[data-hl]")
    if (!mark) return sink()
    const quote = quotes[Number(mark.dataset.hl)]
    if (quote === undefined) return
    float(mark.getBoundingClientRect(), "Remove highlight", "X", () => {
      words.rewrite(withoutQuote(words.body(), quote))
      sink()
    })
  })
  document.addEventListener("selectionchange", onSelect)

  const place = keepPlace(copy, (percent, moved) => tell({ is: "read", doc, percent, moved }))

  const dress = ({ size, width }: ArticleLook) => {
    document.body.style.setProperty("--reading-size", `${size}px`)
    document.body.style.setProperty("--reading-width", `${width}rem`)
  }

  const draw = (body: string) => {
    const now = quotesIn(body)
    if (now.join("\n") === quotes.join("\n") && copy.dataset.marked) return
    quotes = now
    copy.dataset.marked = "yes"
    markQuotes(copy, quotes)
    hint.hidden = quotes.length > 0
  }

  dress(article.look)
  copy.innerHTML = prepare(article.html ?? "", pictureAt)
  draw(words.body())

  return {
    box,
    draw,
    look(look: ArticleLook) {
      const at = place.percent()
      dress(look)
      place.backTo(at)
    },
    highlight() {
      const text = chosen()
      if (!text) return
      words.rewrite(withQuote(words.body(), text))
      tell({ is: "highlighted", doc })
      getSelection()?.removeAllRanges()
    },
    start({ stay = false } = {}) {
      const mark = article.quote === undefined ? null : copy.querySelector(`mark[data-hl="${article.quote}"]`)
      if (stay) place.stay()
      else if (mark) place.holdAt(() => mark.scrollIntoView({ block: "center" }))
      else place.backTo(article.readTo)
      place.start()
    },
    readElsewhere: (to: number) => place.readElsewhere(to),
    close() {
      document.removeEventListener("selectionchange", onSelect)
      place.close()
    },
  }
}

export function noCopy(doc: number, { why, overview, site, hasPage }: Article) {
  const about = `${why ?? "There's no copy of this article to read here."} Some sites don't let Arza read them, or show the article only after you sign in.`
  return el(
    "div",
    "no-copy",
    overview && el("p", "overview", overview),
    el("p", "quiet", about),
    hasPage && button("main", () => tell({ is: "original", doc }), icon("ExternalLink"), `Read it at ${site || "its site"}`),
  )
}
