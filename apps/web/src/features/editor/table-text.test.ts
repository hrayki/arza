import { describe, expect, test } from "vitest"
import { alignsIn, cellsIn, columnAt, isDivider, withColumn, within } from "./table-text"

const words = (line: string) => cellsIn(line).map((cell) => line.slice(cell.from, cell.to).trim())

test.each([
  ["| a | b |", ["a", "b"]],
  ["a | b", ["a", "b"]],
  ["| a \\| b | `x` |", ["a \\| b", "`x`"]],
  ["|  | b |  |", ["", "b", ""]],
  ["| a | b", ["a", "b"]],
  ["||", [""]],
])("the cells of %j are %j", (line, cells) => {
  expect(words(line)).toEqual(cells)
})

test("the row of dashes says how columns line up, and other rows aren't one", () => {
  expect(alignsIn("| :-- | :-: | --: | --- |")).toEqual(["left", "center", "right", undefined])
  expect([isDivider("|---|"), isDivider("| - | - |"), isDivider("| a | - |"), isDivider("| |")]).toEqual([true, true, false, false])
})

test("the cursor lands between the pipes of an empty cell", () => {
  const line = "|  | b |"
  expect(within(line, cellsIn(line)[0])).toEqual({ from: 2, to: 2 })
})

describe("a column added and taken away leaves the cells as they were", () => {
  test.each(["| a | b |", "a | b", "| a | b", "| --- | :-: |"])("%j", (line) => {
    for (const after of [0, 1]) {
      const { at, insert } = withColumn(line, after)
      const wider = line.slice(0, at) + insert + line.slice(at)
      expect(cellsIn(wider)).toHaveLength(3)
      const taken = columnAt(wider, after + 1)!
      expect(words(wider.slice(0, taken.from) + wider.slice(taken.to))).toEqual(words(line))
    }
  })
})
