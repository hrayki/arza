import type { QueryClient } from "@tanstack/react-query"
import { useEffect, useMemo, useSyncExternalStore } from "react"
import { api, ApiError, unwrap } from "@/api/client"
import { getItem } from "@/api/items"
import { keepItem, refresh } from "@/api/keys"
import type { Entity, NewEntity } from "@/api/schema"
import { Edits, type Change, type Draft, type Failure, type Server } from "@/lib/edits"
import { newId } from "@/lib/new-id"
import { shelf } from "@/lib/stored"

const tab = Math.random().toString(36).slice(2)

const isObject = (kept: unknown): kept is Record<string, unknown> => typeof kept === "object" && kept !== null

const drafts = shelf("arza.unsaved.", (kept): Draft | undefined => {
  if (!isObject(kept) || typeof kept.id !== "string" || !isObject(kept.mine) || !isObject(kept.base)) return undefined
  const { id, mine, base, sent, type, parent, name, version, at } = kept
  return {
    id,
    mine,
    base,
    sent: isObject(sent) ? (sent as Draft["sent"]) : {},
    parent: typeof parent === "string" ? parent : undefined,
    type: typeof type === "string" ? (type as Draft["type"]) : "",
    name: typeof name === "string" ? name : "",
    version: Number(version) || 0,
    at: Number(at) || 0,
  }
})

const open = new Map<string, Edits>()
const listeners = new Set<() => void>()
let client: QueryClient | undefined
let signedOut = false
let leaving = false
let changes = 0
let telling = false

const keepaliveMost = 60_000
const patience = 30_000
const slowest = 20
const answersWithin = 400

class SignedOut extends Error {}

const server: Server = {
  read: (id) => {
    if (signedOut) return Promise.reject(new SignedOut("You're signed out"))
    return getItem(id)
  },
  save: (id, change, version, { type, parent_id }) => {
    if (signedOut) return Promise.reject(new SignedOut("You're signed out"))
    const size = JSON.stringify(change).length
    const how = { keepalive: leaving && size < keepaliveMost, signal: AbortSignal.timeout(patience + size / slowest) }
    if (version === 0) {
      const item = { title: "", ...change, id, type, parent_id } as NewEntity
      return unwrap(api.POST("/api/v1/entities", { body: item, ...how }))
    }
    return unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { ...change, expected_version: version }, ...how }))
  },
  explain: (err) => {
    const why = err instanceof Error ? err.message : "Something went wrong"
    if (err instanceof SignedOut) return { failure: "refused", why }
    return { failure: err instanceof ApiError ? failureOf(err.status) : "passing", why }
  },
}

function failureOf(status: number): Failure {
  if (status === 409) return "conflict"
  if (status === 404 || status === 410) return "gone"
  return status >= 500 || status === 408 || status === 429 ? "passing" : "refused"
}

function saved(item: Entity, change: Change, isNew: boolean) {
  if (!client) return
  if (isNew) {
    keepItem(client, item)
    refresh(client, item.type)
    return
  }
  keepItem(
    client,
    item,
    (["title", "body", "properties"] as const).filter((part) => change[part] !== undefined),
  )
}

function tell() {
  changes++
  if (telling) return
  telling = true
  queueMicrotask(() => {
    telling = false
    listeners.forEach((l) => l())
  })
}

function editsOf(id: string): Edits {
  const known = open.get(id)
  if (known) return known
  const own = `${id}.${tab}`
  const edits = new Edits(id, server, { put: (draft) => !signedOut && drafts.put(own, draft), clear: () => drafts.remove(own) }, saved)
  open.set(id, edits)
  edits.subscribe(tell)
  return edits
}

function letGo(edits: Edits) {
  if (edits.idle && open.get(edits.id) === edits) open.delete(edits.id)
}

export function useEdits(item: Entity): Edits {
  const { id } = item
  const edits = useMemo(() => editsOf(id), [id])
  if (!edits.opened) edits.seen(item)
  useSyncExternalStore(edits.subscribe, edits.current)
  useEffect(() => edits.seen(item), [edits, item])
  useEffect(() => {
    edits.watched++
    tell()
    return () => {
      edits.watched--
      tell()
      void edits.flush().then(() => letGo(edits))
    }
  }, [edits])
  return edits
}

const unsaved = () => [...open.values()].filter((e) => e.unsaved)

export const hasUnsaved = () => unsaved().length > 0

export function useUnsaved(): Edits[] {
  useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => void listeners.delete(l)
    },
    () => changes,
  )
  return unsaved()
}

export function save(edits: Edits, change: Change) {
  edits.rewrite(change, { hold: true })
  void edits.flush()
}

export async function addToBody(id: string, words: string) {
  const item = await getItem(id)
  const edits = editsOf(id)
  if (!edits.opened) edits.seen(item)
  const body = edits.text("body").trimEnd()
  save(edits, { body: body ? `${body}\n\n${words}\n` : `${words}\n` })
}

export function create({ id = newId(), type, title, body, parent_id, ...more }: NewEntity): Promise<Entity | undefined> {
  const edits = editsOf(id)
  edits.begin(type, { title, body, ...("properties" in more && { properties: { ...more.properties } }) }, parent_id)
  return new Promise((done) => {
    const look = () => {
      if (edits.unsaved) return
      stop()
      done(edits.isNew ? undefined : edits.item)
    }
    const stop = edits.subscribe(look)
    void edits.flush().then(() => letGo(edits))
  })
}

export async function saveFirst(id: string) {
  await open.get(id)?.flush()
}

export function letGoOf(id: string) {
  const edits = open.get(id)
  if (!edits) return
  edits.drop()
  letGo(edits)
}

const tabOf = (key: string) => key.slice(key.lastIndexOf(".") + 1)
const lockOf = (name: string) => `arza.tab.${name}`
const awaited = new Set<string>()
const answers = new Map<string, () => void>()
const tabs = typeof BroadcastChannel === "undefined" ? undefined : new BroadcastChannel("arza.tabs")
if (tabs)
  tabs.onmessage = ({ data }: MessageEvent<{ asked?: string; here?: string }>) => {
    if (data.asked === tab) tabs.postMessage({ here: tab })
    if (data.here) answers.get(data.here)?.()
  }

function onceClosed(other: string, then: () => void) {
  if (navigator.locks) {
    void navigator.locks.request(lockOf(other), then)
    return
  }
  const silent = setTimeout(() => {
    answers.delete(other)
    then()
  }, answersWithin)
  answers.set(other, () => {
    clearTimeout(silent)
    answers.delete(other)
    awaited.delete(other)
  })
  tabs?.postMessage({ asked: other })
}

function takeKept(from?: string) {
  const kept = drafts.all().filter(({ key }) => tabOf(key) !== tab && (from === undefined || tabOf(key) === from))
  for (const { key, value } of kept.sort((a, b) => a.value.at - b.value.at)) editsOf(value.id).restore(value, () => drafts.remove(key))
}

function takeFromClosedTabs() {
  const oldestFirst = drafts.all().sort((a, b) => a.value.at - b.value.at)
  for (const other of new Set(oldestFirst.map(({ key }) => tabOf(key)))) {
    if (other === tab || awaited.has(other)) continue
    awaited.add(other)
    onceClosed(other, () => {
      awaited.delete(other)
      if (signedOut) return
      takeKept(other)
      sendAll()
    })
  }
}

export async function saveEverything(within: number): Promise<Edits[]> {
  takeKept()
  const time = new Promise((resolve) => setTimeout(resolve, within))
  await Promise.race([Promise.all(unsaved().map((e) => e.flush())), time])
  return unsaved()
}

export function dropEverything() {
  for (const { id } of unsaved()) letGoOf(id)
}

export function holdInMemory() {
  takeKept()
  signedOut = true
  for (const edits of unsaved()) edits.keep()
}

function sendAll() {
  for (const edits of unsaved()) void edits.flush()
}

export function resumeEditing() {
  signedOut = false
  for (const edits of unsaved()) edits.keep()
  takeFromClosedTabs()
  sendAll()
}

export function startEditing(qc: QueryClient) {
  client = qc
  if (navigator.locks) void navigator.locks.request(lockOf(tab), () => new Promise(() => {}))
  const wake = () => {
    open.forEach((e) => e.wake())
    if (!signedOut) takeFromClosedTabs()
  }
  window.addEventListener("online", wake)
  window.addEventListener("pageshow", () => (leaving = false))
  window.addEventListener("pagehide", () => {
    leaving = true
    for (const edits of unsaved()) edits.keep()
    sendAll()
  })
  document.addEventListener("visibilitychange", () => (document.visibilityState === "hidden" ? sendAll() : wake()))
  window.addEventListener("beforeunload", (e) => {
    if (unsaved().some((edits) => edits.onlyInMemory)) e.preventDefault()
  })
}
