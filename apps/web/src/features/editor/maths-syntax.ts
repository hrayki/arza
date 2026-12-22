import { tags as t } from "@lezer/highlight"
import type { BlockContext, Line, MarkdownConfig } from "@lezer/markdown"

const dollar = 36
const mostLines = 200

const wordy = /[0-9A-Za-z]/
const price = /^\d[\d.,]*(\s|$)/
const reckons = /[\\=+*/^_{}<>-]/

export function mathEnd(text: string, from: number): number {
  const marks = text.charCodeAt(from + 1) === dollar ? 2 : 1
  if (from > 0 && /[0-9A-Za-z$\\]/.test(text[from - 1])) return -1
  const start = from + marks
  if (marks === 1 && /\s|^$/.test(text[start] ?? "")) return -1
  for (let at = start; at < text.length; at++) {
    const code = text.charCodeAt(at)
    if (code === 92) {
      at++
      continue
    }
    if (code !== dollar) continue
    if (marks === 2) {
      if (text.charCodeAt(at + 1) !== dollar) continue
      return text.slice(start, at).trim() ? at + 2 : -1
    }
    if (at === start || /\s/.test(text[at - 1]) || wordy.test(text[at + 1] ?? "")) return -1
    const inside = text.slice(start, at)
    if (inside.includes("\n\n")) return -1
    return price.test(inside) && inside.trim().includes(" ") && !reckons.test(inside) ? -1 : at + 1
  }
  return -1
}

function mathBlock(cx: BlockContext, line: Line): boolean {
  const first = line.text.slice(line.pos)
  if (!first.startsWith("$$")) return false
  const from = cx.lineStart + line.pos
  const whole = first.trimEnd()
  const add = (to: number) => {
    cx.nextLine()
    cx.addElement(cx.elt("BlockMath", from, to, [cx.elt("MathMark", from, from + 2), cx.elt("MathMark", to - 2, to)]))
  }
  const closes = whole.indexOf("$$", 2)
  if (closes >= 0) {
    if (closes !== whole.length - 2 || !whole.slice(2, -2).trim()) return false
    add(from + whole.length)
    return true
  }
  if (cx.depth > 1) return false
  let text = first
  for (let n = 0; n < mostLines && cx.nextLine() && line.text.trim(); n++) {
    const said = line.text.trimEnd()
    if (said.endsWith("$$")) {
      add(cx.lineStart + said.length)
      return true
    }
    text += "\n" + line.text
  }
  cx.addElement(cx.elt("Paragraph", from, from + text.length, []))
  return true
}

export const mathSyntax: MarkdownConfig = {
  defineNodes: [
    { name: "InlineMath", style: t.special(t.monospace) },
    { name: "BlockMath", block: true, style: t.special(t.monospace) },
    { name: "MathMark", style: t.processingInstruction },
  ],
  parseInline: [
    {
      name: "InlineMath",
      before: "Emphasis",
      parse(cx, next, pos) {
        if (next !== dollar) return -1
        const end = mathEnd(cx.text, pos - cx.offset)
        if (end < 0) return -1
        const to = cx.offset + end
        const marks = cx.char(pos + 1) === dollar ? 2 : 1
        return cx.addElement(cx.elt("InlineMath", pos, to, [cx.elt("MathMark", pos, pos + marks), cx.elt("MathMark", to - marks, to)]))
      },
    },
  ],
  parseBlock: [{ name: "BlockMath", before: "FencedCode", parse: mathBlock, endLeaf: (_cx, line) => line.text.trim() === "$$" }],
}
