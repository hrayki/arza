import { ChangeSet, Text } from "@codemirror/state"
import { expect, test } from "vitest"
import { Agreed } from "./agreed"

function dice(seed: number) {
  let state = seed
  return (most: number) => {
    state = (state * 1103515245 + 12345) % 2147483648
    return state % most
  }
}

type Typed = { body: string; seq: number; revision: number }
type Told = { heard: number } | { words: string; revision: number; after: number }

function talk(seed: number) {
  const roll = dice(seed)
  const start = "one two three\nfour five"
  const agreed = new Agreed(0)
  let page = Text.of(start.split("\n"))
  const app = { words: start, revision: 0, heard: 0 }
  const toApp: Typed[] = []
  const toPage: Told[] = []
  const typed: string[] = []
  const elsewhere: string[] = []

  const between = (text: string) => {
    const gaps = [...text.matchAll(/\s|$/g)].map((gap) => gap.index)
    return gaps[roll(gaps.length)]
  }

  const type = () => {
    const token = `w${typed.length + elsewhere.length}`
    typed.push(token)
    const changes = ChangeSet.of({ from: between(page.toString()), insert: ` ${token}` }, page.length)
    const told = agreed.typed(changes, page)
    page = changes.apply(page)
    toApp.push({ body: page.toString(), ...told })
  }
  const changeElsewhere = () => {
    const token = `w${typed.length + elsewhere.length}`
    elsewhere.push(token)
    const at = between(app.words)
    app.words = `${app.words.slice(0, at)} ${token}${app.words.slice(at)}`
    app.revision++
    toPage.push({ words: app.words, revision: app.revision, after: app.heard })
  }
  const appHears = () => {
    const message = toApp.shift()
    if (!message || message.revision !== app.revision) return
    app.words = message.body
    app.heard = message.seq
    toPage.push({ heard: message.seq })
  }
  const pageHears = () => {
    const message = toPage.shift()
    if (!message) return
    if ("heard" in message) return agreed.heard(message.heard)
    const { changes, again } = agreed.replaced(message.words, message.revision, message.after, page)
    page = changes.apply(page)
    if (again) toApp.push({ body: page.toString(), ...again })
  }

  for (let n = 0; n < 60; n++) [type, type, changeElsewhere, appHears, appHears, pageHears, pageHears][roll(7)]()
  while (toApp.length || toPage.length) {
    appHears()
    pageHears()
  }
  return { page: page.toString(), app: app.words, written: [start, ...typed, ...elsewhere].join(" ") }
}

const wordsIn = (text: string) => text.split(/\s+/).sort().join(" ")

test("what is typed and what another device writes both stay, however late each side hears of it", () => {
  for (let seed = 1; seed <= 2000; seed++) {
    const { page, app, written } = talk(seed)
    expect(page, `seed ${seed}`).toBe(app)
    expect(wordsIn(page), `seed ${seed}`).toBe(wordsIn(written))
  }
})

test("a title typed while the note changes elsewhere is told again, and one that was heard gives way", () => {
  const agreed = new Agreed(0)
  const shown = Text.of(["body"])
  const { seq } = agreed.titled()
  expect(agreed.replaced("body", 1, seq - 1, shown).title).toEqual({ seq: 2, revision: 1 })
  expect(agreed.replaced("body", 2, 2, shown).title).toBe("theirs")
})
