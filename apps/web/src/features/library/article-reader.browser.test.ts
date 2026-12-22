import { expect, test } from "vitest"
import { prepare } from "./article-reader"

test("a picture is asked for over https, and a code sample that shows one stays as written", () => {
  const page = document.createElement("div")
  page.innerHTML = prepare(
    `<p><img src="http://site.example/a.png" alt="A"></p><pre><code>&lt;img src="http://site.example/b.png"&gt;</code></pre>`,
  )
  expect(page.querySelector("img")?.getAttribute("src")).toBe("https://site.example/a.png")
  expect(page.querySelector("code")?.textContent).toBe(`<img src="http://site.example/b.png">`)
})
