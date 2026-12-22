import { expect, test } from "vitest"
import { justify } from "./justified"

const wide = 1000
const gap = 4

test("every row but the last fills the width, near the height asked for, and no photo is lost", () => {
  const shapes = Array.from({ length: 97 }, (_, i) => [1.5, 0.67, 1, 1.78, 0.75][(i * 7) % 5])
  const rows = justify(shapes, wide, gap, 200)
  expect(rows.flatMap(({ from, count }) => Array.from({ length: count }, (_, i) => from + i))).toEqual(shapes.map((_, i) => i))
  for (const { from, count, height } of rows.slice(0, -1)) {
    const across = shapes.slice(from, from + count).reduce((sum, shape) => sum + shape * height, gap * (count - 1))
    expect(across).toBeCloseTo(wide)
    expect(height).toBeGreaterThan(130)
    expect(height).toBeLessThan(300)
  }
})

test("photos that don't fill a row keep the height asked for", () => {
  expect(justify([1.5, 1.5], wide, gap, 200)).toEqual([{ from: 0, count: 2, height: 200, full: false }])
})

test("one very wide photo gets a row of its own on a narrow screen", () => {
  expect(justify([2.4, 1], 300, gap, 180)[0]).toEqual({ from: 0, count: 1, height: 125, full: true })
})
