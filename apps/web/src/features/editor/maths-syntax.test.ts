import { expect, test } from "vitest"
import { mathEnd } from "./maths-syntax"

const maths = (text: string) => {
  const found: string[] = []
  for (let at = 0; at < text.length; at++) {
    if (text[at] !== "$") continue
    const end = mathEnd(text, at)
    if (end < 0) continue
    found.push(text.slice(at, end))
    at = end - 1
  }
  return found
}

test.each([
  ["the small ones cost $5 and $10 for the big ones", []],
  ["from $5 to 10$ each", []],
  ["$5-$10, or US$5 and A$6", []],
  ["$1,200 rent, $80 power", []],
  ["$HOME and $PATH", []],
  ["$HOME:$PATH", []],
  ["a lone $ sign, and another $ here", []],
  ["\\$5$ stays a price", []],
  ["the load is $F = \\frac{m g}{2}$, so", ["$F = \\frac{m g}{2}$"]],
  ["$x$ and $y$, or $2$", ["$x$", "$y$", "$2$"]],
  ["$5 + x$ euros and $3 left", ["$5 + x$"]],
  ["$\\$5 + t$", ["$\\$5 + t$"]],
  ["$$a^2 + b^2$$ in a line", ["$$a^2 + b^2$$"]],
  ["$$$$ and $$ $$", []],
])("in %j the maths is %j", (text, found) => {
  expect(maths(text)).toEqual(found)
})
