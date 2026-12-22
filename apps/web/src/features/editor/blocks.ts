import { syntaxTree } from "@codemirror/language"
import { type EditorState, type Extension, type Range, StateEffect, StateField, type Transaction } from "@codemirror/state"
import { Decoration, type DecorationSet, EditorView, ViewPlugin, type ViewUpdate, WidgetType } from "@codemirror/view"
import type { Tree } from "@lezer/common"
import { isFocused, isTouched } from "./focus"
import { mathsElement, texIn } from "./inline"
import { loadMaths, mathsHTML, mathsReady } from "./maths"
import { pictures, pictureSource, PictureWidget, type PictureSource } from "./pictures"
import { activeTable, TableWidget } from "./table"

export const mathsLoaded = StateEffect.define<null>()

type Block = { from: number; to: number } & (
  { kind: "picture"; picture: PictureSource } | { kind: "maths"; source: string } | { kind: "table"; source: string }
)

type Drawn = { tree: Tree; blocks: Block[]; touched: string; decorations: DecorationSet; asked: boolean }

function blocksIn(state: EditorState): { blocks: Block[]; maths: boolean } {
  const blocks: Block[] = []
  let maths = false
  const at = syntaxTree(state).cursor()
  if (!at.firstChild()) return { blocks, maths }
  do {
    if (at.name === "Table" || at.name === "BlockMath") {
      const [from, to] = [state.doc.lineAt(at.from).from, state.doc.lineAt(at.to).to]
      const source = state.sliceDoc(from, to)
      if (at.name === "Table") {
        blocks.push({ kind: "table", from, to, source })
        continue
      }
      maths = true
      const { tex, display } = texIn(source.trim())
      if (mathsReady() && mathsHTML(tex, display) !== null) blocks.push({ kind: "maths", from, to, source: source.trim() })
    } else if (at.name === "Paragraph" && state.sliceDoc(at.from, at.from + 2) === "![") {
      const only = at.node.firstChild
      const picture = only?.name === "Image" && only.from === at.from && only.to === at.to && pictureSource(state, only)
      if (picture) blocks.push({ kind: "picture", from: state.doc.lineAt(at.from).from, to: state.doc.lineAt(at.to).to, picture })
    }
  } while (at.nextSibling())
  return { blocks, maths }
}

const touchedIn = (state: EditorState, blocks: Block[]) =>
  isFocused(state)
    ? blocks
        .filter((b) => isTouched(state, b.from, b.to))
        .map((b) => b.from)
        .join()
    : ""

function decorate(state: EditorState, blocks: Block[]): DecorationSet {
  const out: Range<Decoration>[] = []
  for (const block of blocks) {
    const { from, to } = block
    const touched = isTouched(state, from, to)
    const widget =
      block.kind === "picture"
        ? new PictureWidget(block.picture, true)
        : block.kind === "maths"
          ? new MathsWidget(block.source, true)
          : new TableWidget(block.source, from)
    if (!touched) out.push(Decoration.replace({ widget, block: true }).range(from, to))
    else if (block.kind !== "table") out.push(Decoration.widget({ widget, block: true, side: 1 }).range(to))
  }
  return Decoration.set(out)
}

function draw(state: EditorState, was?: Drawn): Drawn {
  const tree = syntaxTree(state)
  const { blocks, maths } = blocksIn(state)
  return { tree, blocks, touched: touchedIn(state, blocks), decorations: decorate(state, blocks), asked: maths || was?.asked === true }
}

function blockAt(tree: Tree, from: number, to: number) {
  const node = tree.topNode.childBefore(from + 1)
  return node && node.to >= to ? node : null
}

function keepsItsBlocks(tr: Transaction, { tree, blocks }: Drawn): boolean {
  const now = syntaxTree(tr.state)
  let keeps = true
  tr.changes.iterChangedRanges((fromA, toA, fromB, toB) => {
    const before = keeps && blockAt(tree, fromA, toA)
    const after = before && blockAt(now, fromB, toB)
    keeps =
      !!after &&
      before.name === after.name &&
      tr.changes.mapPos(before.from, -1) === after.from &&
      tr.changes.mapPos(before.to, 1) === after.to &&
      tr.state.sliceDoc(after.from, after.from + 2) !== "![" &&
      !blocks.some((b) => b.from <= before.to && b.to >= before.from)
  })
  return keeps
}

function moved(tr: Transaction, value: Drawn): Drawn {
  const blocks = value.blocks.map((b) => ({ ...b, from: tr.changes.mapPos(b.from, 1), to: tr.changes.mapPos(b.to, -1) }))
  return { ...value, tree: syntaxTree(tr.state), blocks, decorations: value.decorations.map(tr.changes) }
}

const redraws = (tr: Transaction) =>
  tr.effects.some((e) => e.is(mathsLoaded)) ||
  tr.state.field(pictures) !== tr.startState.field(pictures) ||
  (!tr.docChanged && syntaxTree(tr.state) !== syntaxTree(tr.startState))

const drawnBlocks = StateField.define<Drawn>({
  create: (state) => draw(state),
  update(value, tr) {
    if (redraws(tr)) return draw(tr.state, value)
    if (tr.docChanged && !keepsItsBlocks(tr, value)) return draw(tr.state, value)
    if (tr.docChanged) value = moved(tr, value)
    const touched = touchedIn(tr.state, value.blocks)
    return touched === value.touched ? value : { ...value, touched, decorations: decorate(tr.state, value.blocks) }
  },
  provide: (field) => EditorView.decorations.from(field, (drawn) => drawn.decorations),
})

export class MathsWidget extends WidgetType {
  constructor(
    readonly source: string,
    readonly block: boolean,
  ) {
    super()
  }
  eq(other: MathsWidget) {
    return other.source === this.source && other.block === this.block
  }
  toDOM() {
    const { tex, display } = texIn(this.source)
    const el = mathsElement(tex, display) ?? document.createElement("span")
    el.className = this.block ? "cm-maths-block" : "cm-maths"
    return el
  }
  ignoreEvent() {
    return false
  }
}

const asking = new WeakSet<EditorView>()

export function askForMaths(view: EditorView) {
  if (mathsReady() || asking.has(view)) return
  asking.add(view)
  void loadMaths().then(() => {
    if (mathsReady() && view.dom.isConnected) view.dispatch({ effects: mathsLoaded.of(null) })
  })
}

const mathsWhenNeeded = ViewPlugin.fromClass(
  class {
    asked = false
    constructor(view: EditorView) {
      this.look(view)
    }
    update(u: ViewUpdate) {
      this.look(u.view)
    }
    look(view: EditorView) {
      if (this.asked || !view.state.field(drawnBlocks).asked) return
      this.asked = true
      askForMaths(view)
    }
  },
)

export const blocks: Extension = [pictures, drawnBlocks, mathsWhenNeeded, activeTable]
