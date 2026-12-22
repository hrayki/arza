import { useQueryClient, type QueryClient } from "@tanstack/react-query"
import { useSyncExternalStore } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { listAll } from "@/api/items"
import { keys } from "@/api/keys"
import { uploadFile } from "@/lib/upload"
import { junk, type Picked } from "./api"

export type UploadItem = {
  id: number
  name: string
  size: number
  sent: number
  state: "waiting" | "sending" | "done" | "known" | "failed" | "stopped"
  error?: string
  file: File
  folder?: string
}

type State = { reading: number; items: UploadItem[] }

const parallel = 3

// One queue for the whole app: an upload keeps going, and stays in view, while the user moves around Arza.
let state: State = { reading: 0, items: [] }
const listeners = new Set<() => void>()
let stopper = new AbortController()
let running = 0
let serial = 0
let client: QueryClient | undefined
let tidy: number | undefined

const open = (i: UploadItem) => i.state === "waiting" || i.state === "sending"
const active = () => state.reading > 0 || state.items.some(open)

function set(next: Partial<State>) {
  const was = active()
  state = { ...state, ...next }
  if (was !== active()) {
    if (active()) window.addEventListener("beforeunload", warn)
    else window.removeEventListener("beforeunload", warn)
  }
  window.clearTimeout(tidy)
  if (!active() && state.items.length > 0 && state.items.every((i) => i.state === "done")) tidy = window.setTimeout(clearUploads, 6000)
  listeners.forEach((l) => l())
}

function warn(e: BeforeUnloadEvent) {
  e.preventDefault()
}

const patch = (id: number, change: Partial<UploadItem>) => set({ items: state.items.map((i) => (i.id === id ? { ...i, ...change } : i)) })

async function folders(files: Picked[], into?: string) {
  const made = new Map<string, string | undefined>([["", into]])
  if (!files.some((f) => f.path.length > 0)) return made
  const existing = await listAll(["file_folder"])
  const paths = [...new Set(files.flatMap((f) => f.path.map((_, i) => f.path.slice(0, i + 1).join("/"))))].sort(
    (a, b) => a.split("/").length - b.split("/").length,
  )
  for (const path of paths) {
    const parts = path.split("/")
    const title = parts.at(-1)!
    const parent = made.get(parts.slice(0, -1).join("/"))
    const found = existing.find((f) => f.title === title && (f.parent_id ?? undefined) === parent)
    made.set(
      path,
      found?.id ?? (await unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title, parent_id: parent } }))).id,
    )
  }
  void client?.invalidateQueries({ queryKey: keys.folders })
  return made
}

async function send(item: UploadItem) {
  const signal = stopper.signal
  patch(item.id, { state: "sending", sent: 0, error: undefined })
  try {
    const res = await uploadFile(item.file, {
      folder: item.folder,
      signal,
      onProgress: (fraction) => patch(item.id, { sent: Math.round(fraction * item.size) }),
    })
    patch(item.id, { state: res.duplicate ? "known" : "done", sent: item.size })
  } catch (err) {
    if (signal.aborted) patch(item.id, { state: "stopped" })
    else patch(item.id, { state: "failed", error: err instanceof Error && err.message ? err.message : "upload failed" })
  }
  void client?.invalidateQueries({ queryKey: keys.files })
  if (!state.items.some(open)) for (const ms of [0, 2000, 6000, 12000]) window.setTimeout(lookAgain, ms)
}

function lookAgain() {
  for (const queryKey of [keys.photos, keys.music]) void client?.invalidateQueries({ queryKey })
}

function pump() {
  while (running < parallel) {
    const next = state.items.find((i) => i.state === "waiting")
    if (!next) return
    running++
    void send(next).finally(() => {
      running--
      pump()
    })
  }
}

async function add(qc: QueryClient, source: Picked[] | Promise<Picked[]>, into?: string) {
  client = qc
  const signal = stopper.signal
  if (!active()) state = { ...state, items: [] }
  set({ reading: state.reading + 1 })
  try {
    const files = (await source).filter((p) => !junk(p.file.name) && !p.path.some(junk))
    const made = files.length > 0 ? await folders(files, into) : new Map<string, string | undefined>()
    if (signal.aborted) return
    const items = files.map(({ file, path }): UploadItem => ({
      id: ++serial,
      name: file.name,
      size: file.size,
      sent: 0,
      state: "waiting",
      file,
      folder: made.get(path.join("/")),
    }))
    set({ items: [...state.items, ...items] })
  } catch (err) {
    toast.error(err instanceof Error && err.message ? err.message : "Couldn't read what was dropped")
  } finally {
    set({ reading: state.reading - 1 })
    pump()
  }
}

export function stopUploads() {
  stopper.abort()
  stopper = new AbortController()
  set({ items: state.items.map((i) => (i.state === "waiting" ? { ...i, state: "stopped" } : i)) })
}

export function retryUploads() {
  set({ items: state.items.map((i) => (i.state === "failed" || i.state === "stopped" ? { ...i, state: "waiting", sent: 0 } : i)) })
  pump()
}

export function clearUploads() {
  if (!active()) set({ items: [] })
}

const subscribe = (l: () => void) => (listeners.add(l), () => void listeners.delete(l))

export function useUploads() {
  const s = useSyncExternalStore(subscribe, () => state)
  return { ...s, active: s.reading > 0 || s.items.some(open) }
}

export function useUpload(folder?: string) {
  const qc = useQueryClient()
  return (picked: Picked[] | Promise<Picked[]>) => void add(qc, picked, folder)
}
