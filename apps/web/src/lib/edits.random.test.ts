import { afterEach, beforeEach, expect, test, vi } from "vitest"
import type { Entity } from "@/api/schema"
import { Edits, type Change, type Draft, type Failure, type Server } from "./edits"

const sessions = 300
const steps = 40

class Trouble extends Error {
  constructor(readonly failure: Failure) {
    super(failure)
  }
}

function dice(seed: number) {
  let state = seed
  return () => {
    state = (state + 0x6d2b79f5) | 0
    let n = Math.imul(state ^ (state >>> 15), 1 | state)
    n = (n + Math.imul(n ^ (n >>> 7), 61 | n)) ^ n
    return ((n ^ (n >>> 14)) >>> 0) / 4294967296
  }
}

beforeEach(() => void vi.useFakeTimers())
afterEach(() => void vi.useRealTimers())

async function writeOnABadConnection(seed: number) {
  const roll = dice(seed)
  const later = (most: number) => new Promise<void>((resolve) => setTimeout(resolve, roll() * most))
  let note = { id: "n", type: "note", title: "", body: "", properties: {}, version: 1 } as Entity
  let trouble = 0.35

  const tabServer = (tab: { closed: boolean }): Server => {
    const heard = async <T>(answer: Promise<T>): Promise<T> => {
      const [settled] = await Promise.allSettled([answer])
      if (tab.closed) return new Promise(() => {})
      if (settled.status === "rejected") throw settled.reason
      return settled.value
    }
    const read = async () => {
      await later(3000)
      if (roll() < trouble) throw new Trouble("passing")
      return note
    }
    const save = async (change: Change, version: number) => {
      const luck = roll()
      await later(3000)
      if (luck < trouble / 2) throw new Trouble("passing")
      if (version !== note.version) throw new Trouble("conflict")
      note = { ...note, ...change, properties: { ...("properties" in note && note.properties), ...change.properties } } as Entity
      note.version = version + 1
      const answer = note
      await later(3000)
      if (luck < trouble) throw new Trouble("passing")
      return answer
    }
    return {
      read: () => heard(read()),
      save: (_id, change, version) => heard(save(change, version)),
      explain: (err) => ({ failure: err instanceof Trouble ? err.failure : "refused", why: String(err) }),
    }
  }

  const kept = new Map<number, Draft>()
  let tab = { closed: false }
  let tabs = 0
  const openTab = () => {
    const own = ++tabs
    const mine = (tab = { closed: false })
    const put = (draft: Draft) => {
      if (!mine.closed) kept.set(own, structuredClone(draft))
      return true
    }
    const clear = () => {
      if (!mine.closed) kept.delete(own)
    }
    return new Edits("n", tabServer(mine), { put, clear })
  }

  let edits = openTab()
  edits.seen(note)
  let body = ""
  let pinned: boolean | null = null
  for (let step = 0; step < steps; step++) {
    const what = roll()
    if (what < 0.5) edits.edit({ body: (body += `word${step} `) })
    else if (what < 0.65) edits.edit({ properties: { pinned: (pinned = pinned ? null : true) } })
    else if (what < 0.75) void edits.flush()
    else if (what < 0.85) {
      tab.closed = true
      const left = [...kept]
      edits = openTab()
      edits.seen(note)
      for (const [key, draft] of left) edits.restore(draft, () => kept.delete(key))
      void edits.flush()
    }
    await vi.advanceTimersByTimeAsync(roll() * [200, 2500, 12_000][step % 3])
    expect(edits.state.is, `session ${seed} asks about its own words`).not.toBe("conflict")
  }

  trouble = 0
  await vi.advanceTimersByTimeAsync(120_000)
  expect({ body: edits.text("body"), left: kept.size, state: edits.state.is }, `session ${seed}`).toEqual({ body, left: 0, state: "saved" })
  expect(note, `session ${seed}`).toMatchObject({ body, properties: pinned === null ? {} : { pinned } })
  expect(("properties" in note && "pinned" in note.properties && note.properties.pinned) || null, `session ${seed}`).toBe(pinned)
}

test("no word is lost and no question asked, whatever fails, arrives late or is closed", async () => {
  for (let seed = 1; seed <= sessions; seed++) await writeOnABadConnection(seed)
})
