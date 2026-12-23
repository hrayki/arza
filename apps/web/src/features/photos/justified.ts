export type Row = { from: number; count: number; height: number; full: boolean }

const flattest = 2.4
const tallest = 0.56

export const shapeOf = ({ width, height }: { width?: number; height?: number }) =>
  width && height ? Math.min(flattest, Math.max(tallest, width / height)) : 1

export function justify(shapes: number[], width: number, gap: number, wanted: number): Row[] {
  const rows: Row[] = []
  let from = 0
  let across = 0
  const heightFor = (count: number, sum: number) => (width - gap * (count - 1)) / sum
  for (let i = 0; i < shapes.length; i++) {
    const count = i - from
    const [without, withIt] = [count > 0 ? heightFor(count, across) : Infinity, heightFor(count + 1, across + shapes[i])]
    if (withIt > wanted) {
      across += shapes[i]
      continue
    }
    if (without - wanted < wanted - withIt) {
      rows.push({ from, count, height: without, full: true })
      from = i
      across = shapes[i]
    } else {
      rows.push({ from, count: count + 1, height: withIt, full: true })
      from = i + 1
      across = 0
    }
  }
  if (from < shapes.length) rows.push({ from, count: shapes.length - from, height: wanted, full: false })
  return rows
}
