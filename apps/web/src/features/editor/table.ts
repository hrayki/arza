import { ensureSyntaxTree, syntaxTree } from "@codemirror/language"
import { type ChangeSpec, EditorSelection, type EditorState, type Extension, Prec, type Range, StateField } from "@codemirror/state"
import { type Command, Decoration, type DecorationSet, EditorView, keymap, showTooltip, type Tooltip, WidgetType } from "@codemirror/view"
import type { SyntaxNode } from "@lezer/common"
import { isFocused } from "./focus"
import { drawInline } from "./inline"
import { alignsIn, cellsIn, columnAt, emptyRow, isDivider, isEmptyRow, withColumn, within } from "./table-text"

type Table = { first: number; last: number; row: number; column: number }

function tableAt(state: EditorState): Table | null {
  const { main } = state.selection
  let node: SyntaxNode | null = syntaxTree(state).resolveInner(main.head, -1)
  while (node && node.name !== "Table") node = node.parent
  if (!node) {
    node = syntaxTree(state).resolveInner(main.head, 1)
    while (node && node.name !== "Table") node = node.parent
  }
  if (!node || main.from < state.doc.lineAt(node.from).from || main.to > node.to) return null
  const [first, last] = [state.doc.lineAt(node.from).number, state.doc.lineAt(node.to).number]
  const line = state.doc.lineAt(main.head)
  const column = cellsIn(line.text).findIndex((cell) => main.head - line.from <= cell.to)
  return { first, last, row: line.number, column: column < 0 ? cellsIn(line.text).length - 1 : column }
}

function goTo(view: EditorView, row: number, column: number, select: boolean) {
  const line = view.state.doc.line(row)
  const cells = cellsIn(line.text)
  const { from, to } = within(line.text, cells[Math.min(column, cells.length - 1)] ?? { from: 0, to: line.length })
  view.dispatch({
    selection: select ? EditorSelection.range(line.from + from, line.from + to) : EditorSelection.cursor(line.from + to),
    scrollIntoView: true,
    userEvent: "select",
  })
}

const columnsOf = (state: EditorState, table: Table) => cellsIn(state.doc.line(table.first).text).length

function addRow(view: EditorView, after: number, columns: number) {
  const row = Math.max(after, 0)
  const at = view.state.doc.line(row).to
  view.dispatch({
    changes: { from: at, insert: "\n" + emptyRow(columns) },
    selection: { anchor: at + 3 },
    scrollIntoView: true,
    userEvent: "input",
  })
}

const toCell =
  (by: 1 | -1): Command =>
  (view) => {
    const table = tableAt(view.state)
    if (!table) return false
    const columns = columnsOf(view.state, table)
    let [row, column] = [table.row, table.column + by]
    if (column >= columns) [row, column] = [row + 1, 0]
    if (column < 0) [row, column] = [row - 1, columns - 1]
    if (row === table.first + 1) row += by
    if (row < table.first) return true
    if (row > table.last) addRow(view, table.last, columns)
    else goTo(view, row, column, true)
    return true
  }

const rowBelow: Command = (view) => {
  const table = tableAt(view.state)
  if (!table || !view.state.selection.main.empty) return false
  const { doc } = view.state
  const line = doc.line(table.row)
  if (isEmptyRow(line.text) && table.row === table.last && table.row > table.first + 2) {
    const from = doc.line(table.row - 1).to
    view.dispatch({
      changes: { from, to: line.to, insert: "\n\n" },
      selection: { anchor: from + 2 },
      scrollIntoView: true,
      userEvent: "input",
    })
    return true
  }
  const next = table.row === table.first ? table.first + 2 : table.row + 1
  if (next > table.last) addRow(view, table.last, columnsOf(view.state, table))
  else goTo(view, next, table.column, false)
  return true
}

function changeColumns(
  view: EditorView,
  table: Table,
  change: (line: string) => { from: number; to?: number; insert?: string } | undefined,
) {
  const changes: ChangeSpec[] = []
  for (let n = table.first; n <= table.last; n++) {
    const line = view.state.doc.line(n)
    const c = change(line.text)
    if (c) changes.push({ from: line.from + c.from, to: line.from + (c.to ?? c.from), insert: c.insert })
  }
  view.dispatch({ changes, userEvent: "input" })
}

const acts: { label: string; title: string; run: (view: EditorView, table: Table) => void }[] = [
  {
    label: "+ Row",
    title: "Add a row below",
    run: (view, table) => addRow(view, Math.max(table.row, table.first + 1), columnsOf(view.state, table)),
  },
  {
    label: "+ Column",
    title: "Add a column to the right",
    run: (view, table) => {
      changeColumns(view, table, (line) => {
        const { at, insert } = withColumn(line, table.column)
        return { from: at, insert }
      })
      goTo(view, table.row, table.column + 1, true)
    },
  },
  {
    label: "− Row",
    title: "Remove this row",
    run: (view, table) => {
      if (table.row < table.first + 2) return
      const { from, to } = view.state.doc.line(table.row)
      view.dispatch({ changes: { from: from - 1, to }, userEvent: "delete" })
    },
  },
  {
    label: "− Column",
    title: "Remove this column",
    run: (view, table) => changeColumns(view, table, (line) => columnAt(line, table.column)),
  },
]

function toolbar(): Omit<Tooltip, "pos"> {
  return {
    above: true,
    create: (view) => {
      const dom = document.createElement("div")
      dom.className = "cm-table-tools"
      for (const { label, title, run } of acts) {
        const button = document.createElement("button")
        button.type = "button"
        button.textContent = label
        button.title = title
        button.addEventListener("mousedown", (e) => e.preventDefault())
        button.addEventListener("click", () => {
          const table = tableAt(view.state)
          if (table) run(view, table)
          view.focus()
        })
        dom.append(button)
      }
      return { dom, offset: { x: 0, y: 6 } }
    },
  }
}

const widest = 28

function alignCells(state: EditorState, { first, last }: Table): DecorationSet {
  const lines = Array.from({ length: last - first + 1 }, (_, i) => state.doc.line(first + i))
  const widths: number[] = []
  for (const { text } of lines)
    if (!isDivider(text)) cellsIn(text).forEach(({ from, to }, i) => (widths[i] = Math.min(widest, Math.max(widths[i] ?? 3, to - from))))
  const out: Range<Decoration>[] = []
  for (const line of lines) {
    out.push(Decoration.line({ class: isDivider(line.text) ? "cm-table-line cm-table-divider" : "cm-table-line" }).range(line.from))
    cellsIn(line.text).forEach(({ from, to }, i) => {
      if (to > from)
        out.push(
          Decoration.mark({ attributes: { style: `min-width:${widths[i] ?? 3}ch` }, class: "cm-table-cell" }).range(
            line.from + from,
            line.from + to,
          ),
        )
    })
  }
  return Decoration.set(out, true)
}

type Active = { key: string; decorations: DecorationSet; tooltip: Tooltip | null }

const none: Active = { key: "", decorations: Decoration.none, tooltip: null }

const active = StateField.define<Active>({
  create: () => none,
  update(value, tr) {
    const table = isFocused(tr.state) ? tableAt(tr.state) : null
    if (!table) return none
    const key = `${table.first} ${table.last}`
    if (key === value.key && !tr.docChanged) return value
    return {
      key,
      decorations: alignCells(tr.state, table),
      tooltip: { ...(value.tooltip ?? toolbar()), pos: tr.state.doc.line(table.first).from },
    }
  },
  provide: (field) => [EditorView.decorations.from(field, (v) => v.decorations), showTooltip.from(field, (v) => v.tooltip)],
})

export const activeTable: Extension = [
  active,
  Prec.highest(
    keymap.of([
      { key: "Tab", run: toCell(1), shift: toCell(-1) },
      { key: "Enter", run: rowBelow },
    ]),
  ),
]

export class TableWidget extends WidgetType {
  constructor(
    readonly source: string,
    readonly from: number,
  ) {
    super()
  }
  eq(other: TableWidget) {
    return other.source === this.source
  }
  get estimatedHeight() {
    return (this.source.split("\n").length - 1) * 34 + 20
  }
  toDOM(view: EditorView) {
    const { state } = view
    const box = document.createElement("div")
    box.className = "cm-table-box"
    const table = document.createElement("table")
    const tree = ensureSyntaxTree(state, Math.min(state.doc.length, this.from + this.source.length), 50) ?? syntaxTree(state)
    const lines = this.source.split("\n")
    const aligns = alignsIn(lines[1] ?? "")
    const columns = cellsIn(lines[0]).length
    const head = document.createElement("thead")
    const body = document.createElement("tbody")
    let start = this.from
    lines.forEach((text, n) => {
      const at = start
      start += text.length + 1
      if (n === 1) return
      const row = document.createElement("tr")
      const cells = cellsIn(text)
      for (let i = 0; i < columns; i++) {
        const cell = document.createElement(n === 0 ? "th" : "td")
        const own = cells[i]
        const align = aligns[i]
        if (align) cell.style.textAlign = align
        if (own) {
          const { from, to } = within(text, own)
          cell.dataset.at = String(at + to - this.from)
          if (to > from) drawInline(view, state, rowNode(tree.resolveInner(at + from, 1)), at + from, at + to, cell)
        }
        row.append(cell)
      }
      ;(n === 0 ? head : body).append(row)
    })
    table.append(head, body)
    box.append(table)
    box.addEventListener("mousedown", (e) => {
      if (e.button !== 0 || !(e.target instanceof Element) || e.target.closest("a, [data-arza-id]")) return
      const cell = e.target.closest<HTMLElement>("[data-at]")
      if (!cell) return
      e.preventDefault()
      const from = view.posAtDOM(box)
      view.focus()
      view.dispatch({ selection: { anchor: Math.min(from + Number(cell.dataset.at), view.state.doc.length) } })
    })
    return box
  }
  ignoreEvent(event: Event) {
    return event.type !== "mousedown" || !(event.target instanceof Element && event.target.closest("[data-arza-id]"))
  }
}

function rowNode(node: SyntaxNode): SyntaxNode {
  let at = node
  while (at.parent && at.name !== "TableRow" && at.name !== "TableHeader" && at.name !== "Table") at = at.parent
  return at
}
