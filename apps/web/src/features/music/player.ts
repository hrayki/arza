import { useSyncExternalStore } from "react"
import { api } from "@/api/client"
import { contentUrl } from "@/features/files/api"

export type Track = {
  id: string
  title: string
  artist: string
  artist_id?: string
  album?: string
  album_id?: string
  track_number?: number
  disc_number?: number
  duration?: number
  file_id: string
  cover?: string
}

type State = {
  queue: Track[]
  index: number
  playing: boolean
  position: number
  duration: number
}

// One player for the whole app: it keeps playing while the user moves around Arza, and the system's media keys and
// lock screen control it (Media Session).
let state: State = { queue: [], index: -1, playing: false, position: 0, duration: 0 }
const listeners = new Set<() => void>()
let audio: HTMLAudioElement | null = null
let shown = 0
let recordedKey = ""
let playSeq = 0

function recordListenIfDue(a: HTMLAudioElement, force = false) {
  const t = current()
  if (!t) return
  const key = `${playSeq}:${t.id}`
  if (recordedKey === key) return
  const dur = Number.isFinite(a.duration) && a.duration > 0 ? a.duration : (t.duration ?? 0)
  const threshold = dur > 0 ? Math.min(30, dur * 0.5) : 30
  if (!force && a.currentTime < threshold) return
  recordedKey = key
  void api.POST("/api/v1/music/listens", { body: { track_id: t.id, duration_s: dur || a.currentTime } }).catch(() => {})
}

function set(next: Partial<State>) {
  state = { ...state, ...next }
  listeners.forEach((l) => l())
}

const current = () => (state.index >= 0 ? state.queue[state.index] : undefined)

const src = (t: Track) => contentUrl({ id: t.file_id })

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

function load(index: number, autoplay = true) {
  const t = state.queue[index]
  if (!t) return
  playSeq++
  const a = element()
  set({ index, position: 0, duration: t.duration ?? 0 })
  a.src = src(t)
  if (autoplay) void a.play().catch(() => set({ playing: false }))
  mediaSession(t)
}

function shuffled<T>(list: T[]): T[] {
  const out = [...list]
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1))
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  return out
}

/** Plays a list of tracks, from one of them (or shuffled). */
export function playList(tracks: Track[], opts: { start?: string; shuffle?: boolean } = {}) {
  if (!tracks.length) return
  const queue = opts.shuffle ? shuffled(tracks) : tracks
  const at = opts.start
    ? Math.max(
        0,
        queue.findIndex((t) => t.id === opts.start),
      )
    : 0
  set({ queue })
  load(at)
}

export function toggle() {
  const a = element()
  if (!current()) return
  if (a.paused) void a.play().catch(() => {})
  else a.pause()
}

export function next() {
  if (state.index + 1 < state.queue.length) load(state.index + 1)
  else {
    element().pause()
    set({ playing: false })
  }
}

export function previous() {
  const a = element()
  if (a.currentTime > 3 || state.index === 0) a.currentTime = 0
  else load(state.index - 1)
}

export function seek(seconds: number) {
  const a = element()
  a.currentTime = Math.max(0, Math.min(seconds, a.duration || seconds))
  set({ position: a.currentTime })
}

export function stop() {
  const a = element()
  a.pause()
  a.removeAttribute("src")
  set({ queue: [], index: -1, playing: false, position: 0, duration: 0 })
  if ("mediaSession" in navigator) navigator.mediaSession.metadata = null
}

function mediaSession(t: Track) {
  if (!("mediaSession" in navigator)) return
  navigator.mediaSession.metadata = new MediaMetadata({
    title: t.title,
    artist: t.artist,
    album: t.album ?? "",
    artwork: t.cover ? [{ src: new URL(t.cover, location.origin).toString(), sizes: "600x600" }] : [],
  })
  const ms = navigator.mediaSession
  ms.setActionHandler("play", () => toggle())
  ms.setActionHandler("pause", () => toggle())
  ms.setActionHandler("nexttrack", () => next())
  ms.setActionHandler("previoustrack", () => previous())
  ms.setActionHandler("seekto", (d) => d.seekTime !== undefined && seek(d.seekTime))
}

export function usePlayer(): State & { track: Track | undefined } {
  const s = useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => state,
  )
  return { ...s, track: s.index >= 0 ? s.queue[s.index] : undefined }
}
