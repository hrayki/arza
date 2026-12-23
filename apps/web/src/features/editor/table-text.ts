export type Cell = { from: number; to: number }

const divider = /^\s*\|?(\s*:?-+:?\s*\|)*\s*:?-+:?\s*\|?\s*$/

export const isDivider = (line: string) => divider.test(line) && line.includes("-")

export function cellsIn(line: string): Cell[] {
  const pipes: number[] = []
  for (let i = 0; i < line.length; i++) {
    if (line[i] === "\\") i++
    else if (line[i] === "|") pipes.push(i)
  }
  const start = /^\s*\|/.test(line) ? pipes.shift()! + 1 : 0
  const ends = /\|\s*$/.test(line) && pipes.length > 0 ? pipes : [...pipes, line.length]
  const out: Cell[] = []
  let from = start
  for (const to of ends) {
    out.push({ from, to })
    from = to + 1
  }
  return out
}

export function within(line: string, { from, to }: Cell): Cell {
  const text = line.slice(from, to)
  const words = text.trim()
  if (!words) {
    const at = Math.min(from + 1, to)
    return { from: at, to: at }
  }
  const start = from + text.indexOf(words)
  return { from: start, to: start + words.length }
}

export type Align = "left" | "center" | "right" | undefined

export const alignsIn = (line: string): Align[] =>
  cellsIn(line).map(({ from, to }) => {
    const mark = line.slice(from, to).trim()
    return mark.startsWith(":") && mark.endsWith(":") ? "center" : mark.endsWith(":") ? "right" : mark.startsWith(":") ? "left" : undefined
  })

export const emptyRow = (columns: number) => `|${"  |".repeat(columns)}`

export const isEmptyRow = (line: string) => line.includes("|") && !line.replace(/[|\s]/g, "")

export function withColumn(line: string, after: number): { at: number; insert: string } {
  const cells = cellsIn(line)
  const cell = cells[Math.min(after, cells.length - 1)]
  const word = isDivider(line) ? " --- " : "  "
  return line[cell.to] === "|" ? { at: cell.to + 1, insert: `${word}|` } : { at: cell.to, insert: ` |${word}|` }
}

export function columnAt(line: string, column: number): Cell | undefined {
  const cells = cellsIn(line)
  const cell = cells[column]
  if (!cell || cells.length < 2) return undefined
  return line[cell.to] === "|" ? { from: cell.from, to: cell.to + 1 } : { from: cell.from - 1, to: cell.to }
}
