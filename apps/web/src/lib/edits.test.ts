import { afterEach, beforeEach, describe, expect, test, vi } from "vitest"
import type { Entity } from "@/api/schema"
import { Edits, type Change, type Draft, type Failure } from "./edits"

class Trouble extends Error {
  constructor(readonly failure: Failure) {
    super(failure)
  }
}

const note = (body: string, version = 1, more: object = {}) =>
  ({ id: "n", type: "note", title: "Groceries", body, version, properties: {}, ...more }) as Entity

class FakeServer {
  item = note("milk")
  made = 0
  broken: Failure | null = null
  readBroken = false
  saves: Change[] = []
  atOnce = 0
  most = 0
  loseAnswers = false
  private gate: Promise<void> | null = null

  slow() {
    let open = () => {}
    this.gate = new Promise((resolve) => (open = resolve))
    return () => {
      this.gate = null
      open()
    }
  }

  change(change: Change & { locked?: boolean }) {
    const { properties, ...rest } = change
    this.item = {
      ...this.item,
      ...rest,
      ...(rest.title !== undefined && { title: rest.title.trim() }),
      properties: { ...("properties" in this.item && this.item.properties), ...properties },
      version: this.item.version + 1,
    } as Entity
    return this.item
  }

  save = async (_id: string, change: Change, version: number) => {
    this.saves.push(change)
    this.most = Math.max(this.most, ++this.atOnce)
    try {
      await this.gate
      if (this.broken) throw new Trouble(this.broken)
      if (version > 0 && version !== this.item.version) throw new Trouble("conflict")
      if (version === 0 && this.made++ === 0) this.item = note("", 0, { title: "" })
      const saved = version === 0 && this.made > 1 ? this.item : this.change(change)
      if (this.loseAnswers) throw new Trouble("passing")
      return saved
    } finally {
      this.atOnce--
    }
  }

  read = async () => {
    if (this.broken || this.readBroken) throw new Trouble(this.broken ?? "passing")
    return this.item
  }

  explain = (err: unknown) => ({ failure: err instanceof Trouble ? err.failure : ("refused" as const), why: String(err) })
}

class FakeShelf {
  drafts = new Map<string, Draft>()
  put = (draft: Draft) => !!this.drafts.set(draft.id, structuredClone(draft))
  clear = (id: string) => void this.drafts.delete(id)
}

let server: FakeServer
let shelf: FakeShelf

const opened = () => {
  const edits = new Edits("n", server, shelf)
  edits.seen(server.item)
  return edits
}
const type = (edits: Edits, ...bodies: string[]) => bodies.forEach((body) => edits.edit({ body }))
const edit = (edits: Edits, body: string, pinned: boolean | null) => edits.edit({ body, properties: { pinned } })
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms)

beforeEach(() => {
  vi.useFakeTimers()
  server = new FakeServer()
  shelf = new FakeShelf()
})
afterEach(() => vi.useRealTimers())

describe("saving", () => {
  test("words typed while a save is running go in the next one, never beside it", async () => {
    const edits = opened()
    const answer = server.slow()
    type(edits, "milk, eggs")
    await pass(600)
    type(edits, "milk, eggs, b", "milk, eggs, bread")
    expect(edits.state.is).toBe("saving")
    answer()
    await pass(600)
    expect(server.saves).toEqual([{ body: "milk, eggs" }, { body: "milk, eggs, bread" }])
    expect(server.most).toBe(1)
    expect(server.item.body).toBe("milk, eggs, bread")
    expect(edits.state.is).toBe("saved")
    expect(shelf.drafts.size).toBe(0)
  })

  test("leaving the page while a save is running still saves the newest words", async () => {
    const edits = opened()
    const answer = server.slow()
    type(edits, "one")
    void edits.flush()
    type(edits, "one two")
    const left = edits.flush()
    answer()
    await left
    expect(server.item.body).toBe("one two")
    expect(server.most).toBe(1)
  })

  test("a save that fails doesn't put older words back over newer ones", async () => {
    const edits = opened()
    const answer = server.slow()
    type(edits, "one")
    void edits.flush()
    type(edits, "one two")
    server.broken = "passing"
    answer()
    await pass(0)
    expect(edits.text("body")).toBe("one two")
    server.broken = null
    await pass(2000)
    expect(server.item.body).toBe("one two")
  })

  test("someone who never stops typing is saved every five seconds", async () => {
    const edits = opened()
    for (let i = 1; i <= 60; i++) {
      type(edits, "x".repeat(i))
      await pass(200)
    }
    expect(server.saves.length).toBeGreaterThanOrEqual(2)
    expect(server.saves.length).toBeLessThanOrEqual(3)
  })

  test("a title the server trims keeps its space while it's being typed", async () => {
    const edits = opened()
    edits.edit({ title: "Food " })
    await pass(600)
    edits.seen({ ...server.item, version: 9 })
    expect(edits.text("title")).toBe("Food ")
    expect(server.item.title).toBe("Food")
  })
})

describe("a server that can't be reached", () => {
  test("is asked less and less often, and at once when the connection is back", async () => {
    const edits = opened()
    server.broken = "passing"
    type(edits, "eggs")
    const tries: number[] = []
    for (let second = 0; second < 120; second++) {
      const before = server.saves.length
      await pass(1000)
      if (server.saves.length > before) tries.push(second)
    }
    expect(tries).toEqual([0, 2, 6, 14, 30, 60, 90])
    expect(edits.state).toMatchObject({ is: "failed", again: true })
    expect(shelf.drafts.get("n")?.mine).toEqual({ body: "eggs" })

    server.broken = null
    edits.wake()
    await pass(0)
    expect(server.item.body).toBe("eggs")
    expect(edits.state.is).toBe("saved")
  })

  test("typing on while it's away doesn't ask it more often", async () => {
    const edits = opened()
    server.broken = "passing"
    type(edits, "e")
    await pass(600)
    type(edits, "eg")
    await pass(900)
    type(edits, "eggs")
    await pass(900)
    expect(server.saves).toHaveLength(1)
    server.broken = null
    await pass(500)
    expect(server.item.body).toBe("eggs")
  })

  test("an answer that got lost doesn't become a question", async () => {
    const edits = opened()
    server.loseAnswers = true
    type(edits, "eggs")
    await pass(600)
    expect(edits.state.is).toBe("failed")
    server.loseAnswers = false
    await pass(2000)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ body: "eggs", version: 2 })
  })

  test("words typed after an answer got lost follow without a question", async () => {
    const edits = opened()
    server.loseAnswers = true
    type(edits, "eggs")
    await pass(600)
    server.loseAnswers = false
    server.broken = "passing"
    type(edits, "eggs, tea")
    await pass(2000)
    server.broken = null
    type(edits, "eggs, tea, jam")
    await pass(4000)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ body: "eggs, tea, jam", version: 3 })
  })

  test("nor does a lock set somewhere else, right after that", async () => {
    const edits = opened()
    server.loseAnswers = true
    type(edits, "eggs")
    await pass(600)
    server.loseAnswers = false
    edits.seen(server.item)
    type(edits, "eggs, tea")
    server.change({ locked: true })
    await pass(2000)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ body: "eggs, tea", locked: true })
  })

  test("going back to the old words after an answer got lost brings them back there too", async () => {
    const edits = opened()
    server.loseAnswers = true
    type(edits, "eggs")
    await pass(600)
    server.loseAnswers = false
    type(edits, "milk")
    await pass(2000)
    expect(server.item.body).toBe("milk")
    expect(edits.state.is).toBe("saved")
  })

  test("a pin taken off again after an answer got lost is off there too", async () => {
    const edits = opened()
    server.loseAnswers = true
    edits.edit({ properties: { pinned: true } })
    await pass(600)
    server.loseAnswers = false
    edits.edit({ properties: { pinned: null } })
    type(edits, "eggs")
    await pass(2000)
    expect(server.item).toMatchObject({ body: "eggs", properties: { pinned: null } })
  })

  test("doesn't bring back words that were dropped while a save was running", async () => {
    const edits = opened()
    const answer = server.slow()
    type(edits, "eggs")
    void edits.flush()
    edits.drop()
    server.broken = "passing"
    answer()
    await pass(60_000)
    expect(edits.unsaved).toBe(false)
    expect(shelf.drafts.size).toBe(0)
    expect(server.saves).toHaveLength(1)
  })

  test("words it refuses are kept and sent again only when they change", async () => {
    const edits = opened()
    server.broken = "refused"
    type(edits, "far too long")
    await pass(120_000)
    expect(server.saves).toHaveLength(1)
    expect(edits.state).toMatchObject({ is: "failed", again: false })
    server.broken = null
    type(edits, "short")
    await pass(600)
    expect(server.item.body).toBe("short")
  })
})

describe("a change made somewhere else", () => {
  test("to something else in the note, like moving or locking it, asks nothing", async () => {
    const edits = opened()
    server.change({ locked: true })
    server.change({ title: "Shopping" })
    type(edits, "eggs")
    await pass(600)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ body: "eggs", title: "Shopping", locked: true })
    expect(edits.text("title")).toBe("Shopping")
  })

  test("shows at once when it came along with a change of mine to something else", async () => {
    const edits = opened()
    server.change({ body: "milk, from the phone" })
    const shown = edits.replaced
    edits.edit({ title: "Shopping" })
    await pass(600)
    expect(server.item).toMatchObject({ title: "Shopping", body: "milk, from the phone" })
    expect(edits.text("body")).toBe("milk, from the phone")
    expect(edits.replaced).toBeGreaterThan(shown)
  })

  test("or put in here by something other than the editor tells the editor, and typing doesn't", async () => {
    const edits = opened()
    const shown = edits.replaced
    type(edits, "milk, eggs")
    expect(edits.replaced).toBe(shown)
    edits.rewrite({ body: "milk, eggs\n\n> said by somebody" })
    expect(edits.replaced).toBeGreaterThan(shown)
    server.broken = "gone"
    await pass(600)
    const kept = edits.replaced
    edits.drop()
    expect(edits.text("body")).toBe("milk")
    expect(edits.replaced).toBeGreaterThan(kept)
  })

  test("is asked about, with every word of mine kept, even those typed since", async () => {
    const edits = opened()
    server.change({ body: "theirs" })
    type(edits, "mine")
    await pass(600)
    expect(edits.state).toMatchObject({ is: "conflict", theirs: { body: "theirs" } })
    type(edits, "mine, and more")
    await pass(60_000)
    expect(server.item.body).toBe("theirs")
    await edits.keepMine()
    expect(server.item.body).toBe("mine, and more")
    expect(edits.state.is).toBe("saved")
  })

  test("is asked about again when it happens twice", async () => {
    const edits = opened()
    server.change({ body: "theirs" })
    type(edits, "mine")
    await pass(600)
    server.change({ body: "theirs, again" })
    await edits.keepMine()
    expect(edits.state).toMatchObject({ is: "conflict", theirs: { body: "theirs, again" } })
    expect(edits.text("body")).toBe("mine")
  })

  test("can win, and giving in can be taken back", async () => {
    const edits = opened()
    server.change({ body: "theirs" })
    type(edits, "mine")
    await pass(600)
    const before = edits.replaced
    const mine = edits.useTheirs()
    expect(edits.text("body")).toBe("theirs")
    expect(edits.replaced).toBeGreaterThan(before)
    expect(edits.unsaved).toBe(false)
    edits.edit(mine)
    await pass(600)
    expect(server.item.body).toBe("mine")
  })

  test("to how far an article was read wins over a place that couldn't be saved here", async () => {
    server.item = note("", 1, { type: "article", properties: { status: "want", read_to: 0 } })
    const edits = opened()
    server.broken = "passing"
    edits.rewrite({ body: "> said", properties: { read_to: 20, status: "in_progress" } })
    await pass(600)
    server.broken = null
    server.change({ properties: { read_to: 100, status: "done" } })
    await pass(60_000)
    expect(server.item).toMatchObject({ body: "> said", properties: { read_to: 100, status: "done" } })
    expect(edits.state.is).toBe("saved")
  })

  test("that can't be read at first is tried again until it can", async () => {
    const edits = opened()
    server.change({ locked: true })
    server.readBroken = true
    type(edits, "eggs")
    await pass(600)
    expect(edits.state).toMatchObject({ is: "failed", again: true })
    server.readBroken = false
    await pass(2000)
    expect(server.item.body).toBe("eggs")
  })

  test("shows when nothing is unsaved, and an older answer that comes late doesn't", async () => {
    const edits = opened()
    const old = server.item
    edits.seen(server.change({ body: "theirs" }))
    edits.seen(old)
    expect(edits.text("body")).toBe("theirs")

    const answer = server.slow()
    type(edits, "mine")
    await pass(600)
    edits.seen(note("newer still", 9))
    expect(edits.text("body")).toBe("mine")
    answer()
    await pass(0)
    expect(edits.text("body")).toBe("newer still")
  })

  test("a note deleted meanwhile keeps the words until it's back", async () => {
    const edits = opened()
    server.broken = "gone"
    type(edits, "last words")
    await pass(600)
    expect(edits.state.is).toBe("gone")
    expect(shelf.drafts.get("n")?.mine).toEqual({ body: "last words" })
    server.broken = null
    edits.seen(server.change({}))
    await pass(600)
    expect(server.item.body).toBe("last words")
  })
})

describe("the next visit", () => {
  const closed = (edits: Edits, tab: string) => {
    const draft = shelf.drafts.get("n")
    if (!draft) throw new Error("nothing was kept")
    edits.drop()
    return [{ ...draft }, vi.fn<() => void>(), tab] as const
  }

  test("finds the words that weren't saved, and saves them", async () => {
    const before = opened()
    type(before, "typed just before the tab closed")
    const [draft, taken] = closed(before, "a")

    const edits = new Edits("n", server, shelf)
    edits.restore(draft, taken)
    expect(edits.text("body")).toBe("typed just before the tab closed")
    await edits.flush()
    expect(taken).toHaveBeenCalledOnce()
    expect(server.item.body).toBe("typed just before the tab closed")
    expect(shelf.drafts.size).toBe(0)
  })

  test("doesn't ask about what this browser itself was saving when the tab closed", async () => {
    const before = opened()
    const answer = server.slow()
    type(before, "eggs")
    void before.flush()
    type(before, "eggs, tea")
    const [draft, taken] = closed(before, "a")
    answer()
    await pass(0)
    expect(server.item.body).toBe("eggs")

    const edits = new Edits("n", server, shelf)
    edits.restore(draft, taken)
    await edits.flush()
    expect(edits.state.is).toBe("saved")
    expect(server.item.body).toBe("eggs, tea")
  })

  test("nor when that save arrives only after the page is open again", async () => {
    const before = opened()
    const arrives = server.slow()
    edit(before, "eggs", true)
    void before.flush()
    edit(before, "milk", null)
    const [draft, taken] = closed(before, "a")

    const edits = new Edits("n", server, shelf)
    edits.seen(server.item)
    edits.restore(draft, taken)
    void edits.flush()
    arrives()
    await pass(2000)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ body: "milk", properties: { pinned: null } })
  })

  test("asks when the note was changed in between, and doesn't over an old copy of it", async () => {
    const before = opened()
    const old = server.item
    server.change({ body: "milk, eggs" })
    before.seen(server.item)
    type(before, "milk, eggs, tea")
    const [draft, taken] = closed(before, "a")

    const edits = new Edits("n", server, shelf)
    edits.seen(old)
    edits.restore(draft, taken)
    expect(edits.state.is).toBe("editing")
    server.change({ body: "theirs" })
    await edits.flush()
    expect(edits.state).toMatchObject({ is: "conflict", theirs: { body: "theirs" } })
    expect(edits.text("body")).toBe("milk, eggs, tea")
  })

  test("finds what two tabs had, one after the other", async () => {
    const one = opened()
    type(one, "from one tab")
    const first = closed(one, "a")
    const two = opened()
    type(two, "from the other")
    const second = closed(two, "b")

    const edits = new Edits("n", server, shelf)
    edits.restore(first[0], first[1])
    edits.restore(second[0], second[1])
    expect(second[1]).not.toHaveBeenCalled()
    await edits.flush()
    expect(server.item.body).toBe("from one tab")
    await pass(0)
    expect(edits.state).toMatchObject({ is: "conflict", theirs: { body: "from one tab" } })
    expect(edits.text("body")).toBe("from the other")
  })
})

describe("something new", () => {
  const begun = () => {
    const edits = new Edits("n", server, shelf)
    edits.begin("note", { title: "Shopping", body: "milk" })
    return edits
  }

  test("is made once, even when the answer got lost", async () => {
    server.loseAnswers = true
    const edits = begun()
    await edits.flush()
    expect(edits.state).toMatchObject({ is: "failed", again: true })
    server.loseAnswers = false
    await pass(2000)
    expect(edits.state.is).toBe("saved")
    expect(server.item).toMatchObject({ title: "Shopping", body: "milk", version: 1 })
    expect(shelf.drafts.size).toBe(0)
  })

  test("keeps what was typed after the first try, when that one had arrived", async () => {
    server.made = 1
    server.item = note("", 1, { title: "" })
    const edits = begun()
    await edits.flush()
    expect(server.item).toMatchObject({ title: "Shopping", body: "milk", version: 2 })
  })

  test("is still made on the next visit", async () => {
    server.broken = "passing"
    await begun().flush()
    const draft = shelf.drafts.get("n")
    server.broken = null
    server.readBroken = true

    const edits = new Edits("n", server, shelf)
    edits.restore(structuredClone(draft!), () => {})
    expect(edits.label).toBe("Shopping")
    await edits.flush()
    expect(server.item).toMatchObject({ title: "Shopping", body: "milk" })
  })
})
