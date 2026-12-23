const clean = (s: string) => s.replace(/\s+/g, " ").trim().toLowerCase()

export function quotesIn(body: string) {
  const out: string[] = []
  let cur: string[] = []
  const end = () => {
    const quote = cur.join(" ").trim()
    if (quote.length >= 3) out.push(quote)
    cur = []
  }
  for (const line of body.split("\n")) {
    const m = /^\s*>\s?(.*)$/.exec(line)
    if (!m) end()
    else if (m[1].trim()) cur.push(m[1].trim())
  }
  end()
  return out
}

const asQuote = (words: string) =>
  words
    .split(/\n+/)
    .map((l) => `> ${l.trim()}`)
    .join("\n>\n")

export const withQuote = (body: string, words: string) => (body.trim() ? `${body.trimEnd()}\n\n${asQuote(words)}\n` : `${asQuote(words)}\n`)

export function withoutQuote(body: string, quote: string) {
  const lines = body.split("\n")
  const out: string[] = []
  for (let i = 0; i < lines.length;) {
    if (/^\s*>/.test(lines[i])) {
      let j = i
      const block: string[] = []
      while (j < lines.length && /^\s*>/.test(lines[j])) block.push(lines[j++].replace(/^\s*>\s?/, ""))
      if (clean(block.join(" ")) === clean(quote)) {
        i = j
        while (i < lines.length && lines[i].trim() === "" && (out.length === 0 || out[out.length - 1].trim() === "")) i++
        continue
      }
      out.push(...lines.slice(i, j))
      i = j
    } else out.push(lines[i++])
  }
  return out
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim()
}

const inline = new Set(
  "a abbr b bdi bdo cite code del dfn em font i img ins kbd mark q s samp small span strong sub sup time u var wbr".split(" "),
)

const lineOf = (node: Node): Element | null => {
  let el = node.parentElement
  while (el && inline.has(el.localName)) el = el.parentElement
  return el
}

function textIn(root: HTMLElement) {
  const nodes: Text[] = []
  const starts = new Set<Text>()
  let broken = false
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT)
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    if (n instanceof Text) {
      if (broken || (nodes.length > 0 && lineOf(n) !== lineOf(nodes[nodes.length - 1]))) starts.add(n)
      nodes.push(n)
      broken = false
    } else if (n.nodeName === "BR") broken = true
  }
  return { nodes, starts }
}

export function markQuotes(root: HTMLElement, quotes: string[]) {
  for (const m of root.querySelectorAll("mark[data-hl]")) m.replaceWith(...m.childNodes)
  root.normalize()
  if (quotes.length === 0) return
  const { nodes, starts } = textIn(root)
  let flat = ""
  const at: [number, number][] = []
  nodes.forEach((n, ni) => {
    const t = n.data
    if (starts.has(n) && flat && flat[flat.length - 1] !== " ") {
      flat += " "
      at.push([ni, 0])
    }
    for (let i = 0; i < t.length; i++) {
      const ch = t[i]
      if (/\s/.test(ch)) {
        if (flat && flat[flat.length - 1] !== " ") {
          flat += " "
          at.push([ni, i])
        }
      } else {
        flat += ch.toLowerCase()
        at.push([ni, i])
      }
    }
  })
  const cuts = new Map<number, { from: number; to: number; q: number }[]>()
  quotes.forEach((quote, qi) => {
    const q = clean(quote)
    for (let s = flat.indexOf(q); s >= 0 && q; s = flat.indexOf(q, s + q.length)) {
      const [n0, o0] = at[s]
      const [n1, o1] = at[s + q.length - 1]
      for (let ni = n0; ni <= n1; ni++) {
        const from = ni === n0 ? o0 : 0
        const to = ni === n1 ? o1 + 1 : nodes[ni].data.length
        if (to > from) cuts.set(ni, [...(cuts.get(ni) ?? []), { from, to, q: qi }])
      }
    }
  })
  for (const [ni, list] of cuts) {
    for (const c of list.sort((a, b) => b.from - a.from)) {
      const node = nodes[ni]
      if (c.to > node.data.length) continue
      const tail = node.splitText(c.from)
      tail.splitText(c.to - c.from)
      const mark = document.createElement("mark")
      mark.dataset.hl = String(c.q)
      tail.replaceWith(mark)
      mark.append(tail)
    }
  }
}

const candidate = /([^\s,]\S*[^\s,])(\s+[\d.]+[wx])?\s*(?:,|$)/g

export function prepare(html: string, address = (src: string) => src) {
  const { body } = new DOMParser().parseFromString(html, "text/html")
  const safe = (src: string) => address(src.replace(/^http:\/\//i, "https://"))
  for (const picture of body.querySelectorAll("img, source")) {
    if (picture.localName === "img") {
      picture.setAttribute("loading", "lazy")
      picture.setAttribute("referrerpolicy", "no-referrer")
      const said = picture.getAttribute("alt")
      if (said === null || (!said.trim() && picture.closest("a"))) picture.setAttribute("alt", "Picture")
    }
    const src = picture.getAttribute("src")
    if (src) picture.setAttribute("src", safe(src))
    const srcset = picture.getAttribute("srcset")
    if (srcset) picture.setAttribute("srcset", [...srcset.matchAll(candidate)].map(([, at, size = ""]) => safe(at) + size).join(", "))
  }
  return body.innerHTML
}

const blocks = "p, li, h1, h2, h3, h4, h5, h6, pre, blockquote, figcaption, td, th, dt, dd"

function passagesIn(root: HTMLElement) {
  let before = 0
  const found: { el: HTMLElement; from: number; to: number }[] = []
  for (const el of root.querySelectorAll<HTMLElement>(blocks)) {
    if (el.parentElement?.closest(blocks)) continue
    const from = before
    before += el.textContent.length
    if (before > from) found.push({ el, from, to: before })
  }
  return { found, all: before }
}

type Scroller = HTMLElement | Window

function seenOf(scroller: Scroller) {
  if (scroller instanceof Window) return { top: 0, height: scroller.innerHeight }
  return { top: scroller.getBoundingClientRect().top, height: scroller.clientHeight }
}

function readingLine(scroller: Scroller) {
  const { top, height } = seenOf(scroller)
  return top + height / 3
}

export function readTo(scroller: Scroller, root: HTMLElement) {
  const { top, height } = seenOf(scroller)
  if (root.getBoundingClientRect().bottom <= top + height) return 100
  const line = readingLine(scroller)
  const { found, all } = passagesIn(root)
  let at = 0
  for (const { el, from, to } of found) {
    const box = el.getBoundingClientRect()
    if (box.top > line) break
    at = box.bottom <= line ? to : from + ((line - box.top) / box.height) * (to - from)
  }
  return all ? Math.round((at / all) * 100) : 0
}

export function goTo(scroller: Scroller, root: HTMLElement, percent: number) {
  const { found, all } = passagesIn(root)
  const at = (percent / 100) * all
  const passage = found.find(({ to }) => to >= at)
  if (!passage) return
  const { el, from, to } = passage
  const box = el.getBoundingClientRect()
  scroller.scrollBy(0, box.top + ((at - from) / (to - from)) * box.height - readingLine(scroller))
}
