import { expect, test } from "vitest"
import type { Song } from "@/api/schema"
import { everyone, grown, inOrder, shuffled, withNext, type Entry, type Playing } from "./order"

const songs = "abcde"
const picked = (id: string) => ({ id }) as Song
const said = (entries: Entry[]) => entries.map((e) => (typeof e === "object" ? e.song.id : songs[e])).join("")
const says = ({ entries, place }: Playing) => [said(entries), said([entries[place]])]
const sorted = (text: string) => text.split("").sort().join("")

const pickedAtC = (...ids: string[]): Playing =>
  ids.reduce((now, id) => ({ ...now, entries: withNext(now, picked(id)) }), { entries: everyone(5), place: 2 })

test("shuffle keeps what was picked to play next, right after this song, and puts it back there", () => {
  const mixed = shuffled(pickedAtC("Y", "X"), 5)
  expect(said(mixed.entries).slice(0, 3)).toBe("cXY")
  expect(sorted(said(mixed.entries).slice(3))).toBe("abde")
  expect(says(inOrder(mixed, 5))).toEqual(["abcXYde", "c"])
})

test("shuffle while a picked song plays goes on from where the list was", () => {
  const playing = { ...pickedAtC("Y", "X"), place: 3 }
  const mixed = shuffled(playing, 5)
  expect(said(mixed.entries).slice(0, 2)).toBe("XY")
  expect(says(inOrder(mixed, 5))).toEqual(["abcXYde", "X"])
})

test("a picked song that has played doesn't come back", () => {
  const after = { ...pickedAtC("X"), place: 4 }
  expect(sorted(said(shuffled(after, 5).entries))).toBe("abcde")
  expect(says(inOrder(after, 5))).toEqual(["abcde", "d"])
})

test("songs the server tells about later join behind the picked ones", () => {
  const early = withNext({ entries: everyone(3), place: 2 }, picked("X"))
  expect(said(grown(early, 5, false))).toBe("abcXde")
})
