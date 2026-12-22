import { useSyncExternalStore } from "react"
import { toast } from "sonner"
import { api } from "@/api/client"
import type { Song } from "@/api/schema"
import { contentUrl } from "@/features/files/api"
import { queueOf, songCover, type Queue, type Upcoming } from "./songs"

type State = {
  song?: Song
  place: number
  length: number
  playing: boolean
  position: number
  duration: number
  shuffled: boolean
  repeats: boolean
  arranged: number
}

const silent: State = { place: -1, length: 0, playing: false, position: 0, duration: 0, shuffled: false, repeats: false, arranged: 0 }

type Entry = number | Song

let state = silent
let queue: Upcoming | undefined
let order: Entry[] | undefined
let size = 0
let audio: HTMLAudioElement | undefined
let shown = 0
let turn = 0
let recorded = false
const listeners = new Set<() => void>()

function set(next: Partial<State>) {
  state = { ...state, ...next }
  listeners.forEach((l) => l())
}

function recordListenIfDue(a: HTMLAudioElement, force = false) {
  const { song } = state
  if (!song || recorded) return
  const length = Number.isFinite(a.duration) && a.duration > 0 ? a.duration : song.duration
  if (!force && a.currentTime < (length > 0 ? Math.min(30, length * 0.5) : 30)) return
  recorded = true
  void api.POST("/api/v1/music/listens", { body: { track_id: song.id, duration_s: length || a.currentTime } }).catch(() => {})
}

function element(): HTMLAudioElement {
  if (audio) return audio
  const a = new Audio()
  a.preload = "auto"
  a.addEventListener("play", () => set({ playing: true }))
  a.addEventListener("pause", () => set({ playing: false }))
  a.addEventListener("ended", () => {
    recordListenIfDue(a, true)
    next()
  })
  a.addEventListener("loadedmetadata", () => set({ duration: a.duration || 0 }))
  a.addEventListener("timeupdate", () => {
    recordListenIfDue(a)
    const now = Date.now()
    if (now - shown > 500) {
      shown = now
      set({ position: a.currentTime })
    }
  })
  audio = a
  return a
}

const everyone = (length: number): Entry[] => Array.from({ length }, (_, i) => i)

async function songAt(place: number): Promise<Song | undefined> {
  const entry = order ? order[place] : place
  return typeof entry === "object" ? entry : queue?.at(entry)
}

function begin(place: number, song: Song) {
  const a = element()
  recorded = false
  set({ song, place, position: 0, duration: song.duration })
  a.src = contentUrl({ id: song.file_id, version: song.version })
  void a.play().catch(() => set({ playing: false }))
  mediaSession(song)
  if (place + 1 < state.length) void songAt(place + 1)?.catch(() => undefined)
}

async function go(place: number, playing?: Song) {
  const mine = ++turn
  try {
    const song = await songAt(place)
    if (mine !== turn) return
    if (song && song.id !== playing?.id) begin(place, song)
    else if (place + 1 < state.length) await go(place + 1, playing)
    else rest()
  } catch (err) {
    if (mine !== turn) return
    element().pause()
    toast.error("The next song can't be loaded", {
      description: err instanceof Error ? err.message : undefined,
      action: { label: "Try again", onClick: () => void go(place, playing) },
    })
  }
}

function rest() {
  element().pause()
  set({ playing: false })
}

function shuffled(entries: Entry[]): Entry[] {
  const out = [...entries]
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  return out
}

export async function playQueue(start: Queue, { from = 0, song, shuffle = false }: { from?: number; song?: Song; shuffle?: boolean } = {}) {
  const songs = start()
  queue = songs
  order = undefined
  size = 0
  set({ shuffled: shuffle, arranged: state.arranged + 1 })
  const mine = ++turn
  if (song) {
    set({ length: from + 1 })
    begin(from, song)
  }
  try {
    const length = await songs.size()
    if (queue !== songs) return
    size = length
    set({ length, arranged: state.arranged + 1 })
    if (song) return void songAt(from + 1)?.catch(() => undefined)
    if (mine !== turn || length === 0) return
    if (shuffle) order = shuffled(everyone(length))
    await go(from)
  } catch (err) {
    toast.error("The songs can't be loaded", { description: err instanceof Error ? err.message : undefined })
  }
}

export function toggle() {
  const a = element()
  if (!state.song) return
  if (a.paused) void a.play().catch(() => {})
  else a.pause()
}

export function next() {
  if (state.place + 1 < state.length) void go(state.place + 1, state.song)
  else if (state.repeats && state.length > 0) void go(0)
  else rest()
}

export const jump = (place: number) => void go(place)

export const repeat = (repeats: boolean) => set({ repeats })

const arrange = (entries: Entry[] | undefined, place: number, more: Partial<State> = {}) => {
  order = entries
  set({ place, length: entries?.length ?? size, arranged: state.arranged + 1, ...more })
}

export function shuffle(on: boolean) {
  if (!queue || !state.song) return
  const entries = order ?? everyone(state.length)
  const here = entries[state.place]
  if (on) arrange([here, ...shuffled(entries.toSpliced(state.place, 1))], 0, { shuffled: true })
  else if (typeof here === "object") arrange([here, ...everyone(size)], 0, { shuffled: false })
  else arrange(undefined, here, { shuffled: false })
}

export function playNext(song: Song) {
  if (!queue || !state.song) return void playQueue(queueOf([song]))
  arrange((order ?? everyone(state.length)).toSpliced(state.place + 1, 0, song), state.place)
}

export async function upcoming(most: number): Promise<{ place: number; song: Song }[]> {
  const places = Array.from({ length: Math.min(most, state.length - state.place - 1) }, (_, i) => state.place + 1 + i)
  const songs = await Promise.all(places.map(songAt))
  return places.flatMap((place, i) => {
    const song = songs[i]
    return song ? [{ place, song }] : []
  })
}

export function previous() {
  const a = element()
  if (a.currentTime > 3 || state.place === 0) a.currentTime = 0
  else void go(state.place - 1)
}

export function seek(seconds: number) {
  const a = element()
  a.currentTime = Math.max(0, Math.min(seconds, a.duration || seconds))
  set({ position: a.currentTime })
}

export function stop() {
  turn++
  queue = undefined
  if (audio) {
    audio.pause()
    audio.removeAttribute("src")
  }
  order = undefined
  set({ ...silent, song: undefined, arranged: state.arranged + 1 })
  if ("mediaSession" in navigator) navigator.mediaSession.metadata = null
}

function mediaSession(song: Song) {
  if (!("mediaSession" in navigator)) return
  const cover = songCover(song)
  navigator.mediaSession.metadata = new MediaMetadata({
    title: song.title,
    artist: song.artist,
    album: song.album ?? "",
    artwork: cover ? [{ src: new URL(cover, location.origin).toString(), sizes: "600x600" }] : [],
  })
  const ms = navigator.mediaSession
  ms.setActionHandler("play", () => toggle())
  ms.setActionHandler("pause", () => toggle())
  ms.setActionHandler("nexttrack", () => next())
  ms.setActionHandler("previoustrack", () => previous())
  ms.setActionHandler("seekto", (d) => d.seekTime !== undefined && seek(d.seekTime))
}

export function usePlayer(): State {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => state,
  )
}
