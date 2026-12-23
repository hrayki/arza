import { expect, test } from "vitest"
import { markQuotes, prepare, quotesIn, withoutQuote, withQuote } from "./article-text"

test("a picture is asked for over https, and a code sample that shows one stays as written", () => {
  const page = document.createElement("div")
  page.innerHTML = prepare(
    `<p><img src="http://site.example/a.png" alt="A"></p><pre><code>&lt;img src="http://site.example/b.png"&gt;</code></pre>`,
  )
  expect(page.querySelector("img")?.getAttribute("src")).toBe("https://site.example/a.png")
  expect(page.querySelector("code")?.textContent).toBe(`<img src="http://site.example/b.png">`)
})

test("a highlight over several paragraphs, lines and list items is drawn, and can be taken out again", () => {
  const page = document.body.appendChild(document.createElement("div"))
  page.innerHTML = "<div><p>A path <b>across</b> the grass.</p><p>One<br>two</p><ul><li>First</li><li>Second one</li></ul></div>"
  const range = document.createRange()
  range.setStart(page.querySelector("b")!.firstChild!, 0)
  range.setEnd(page.querySelector("li:last-child")!.firstChild!, 6)
  getSelection()!.removeAllRanges()
  getSelection()!.addRange(range)

  const body = withQuote("Before", getSelection()!.toString())
  const quotes = quotesIn(body)
  markQuotes(page, quotes)
  expect([...page.querySelectorAll("mark")].map((m) => m.textContent)).toEqual(["across", " the grass.", "One", "two", "First", "Second"])
  expect(withoutQuote(body, quotes[0])).toBe("Before")
  page.remove()
})
