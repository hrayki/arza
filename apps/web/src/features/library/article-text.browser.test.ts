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

test("every size of a picture is asked for at the address given for it", () => {
  const html = `<picture><source srcset="http://site.example/w_1,h_2.webp 1x, https://site.example/b.webp 2x"><img src="http://site.example/a.png" srcset="https://site.example/a.png"></picture>`
  const page = document.createElement("div")
  page.innerHTML = prepare(html, (src) => `/outside?address=${encodeURIComponent(src)}`)
  const asked = (name: string) =>
    decodeURIComponent(page.querySelector(name)?.getAttribute("srcset") ?? "").replaceAll("/outside?address=", "")
  expect(asked("source")).toBe("https://site.example/w_1,h_2.webp 1x, https://site.example/b.webp 2x")
  expect(asked("img")).toBe("https://site.example/a.png")
})

test("a picture nobody described is named, or a screen reader reads out its address", () => {
  const page = document.createElement("div")
  page.innerHTML = prepare(
    `<img src="a.png"><img src="b.png" alt=""><a href="/c"><img src="c.png" alt=""></a><img src="d.png" alt="A lake">`,
  )
  expect([...page.querySelectorAll("img")].map(({ alt }) => alt)).toEqual(["Picture", "", "Picture", "A lake"])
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
