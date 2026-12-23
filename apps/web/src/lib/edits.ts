import type { Entity } from "@/api/schema"

export type Change = { title?: string; body?: string; properties?: Record<string, unknown> }

export type SaveState =
  | { is: "saved" }
  | { is: "editing" }
  | { is: "saving" }
  | { is: "failed"; why: string; tries: number; again: boolean }
  | { is: "conflict"; theirs: Entity }
  | { is: "gone" }

type Values = Readonly<Record<string, unknown>>
type Sent = Readonly<Record<string, readonly number[]>>

export type Draft = {
  id: string
  type: Entity["type"] | ""
  parent?: string
  name: string
  mine: Values
  base: Values
  sent: Sent
  version: number
  at: number
}

export type Failure = "conflict" | "gone" | "passing" | "refused"

export type Server = {
  save: (id: string, change: Change, version: number, item: Entity) => Promise<Entity>
  read: (id: string) => Promise<Entity>
  explain: (err: unknown) => { failure: Failure; why: string }
}

export type Shelf = { put: (draft: Draft) => boolean; clear: (id: string) => void }

const wait = 600
const longest = 5_000
const firstRetry = 2_000
const lastRetry = 30_000
const rebases = 5
const sentKept = 50

const words = ["title", "body"] as const

const property = "properties."

const place = property + "read_to"
const placeAndStatus = [place, property + "status"]

function valuesOf({ properties, ...text }: Change): Values {
  const out: Record<string, unknown> = {}
  for (const [key, value] of Object.entries(text)) if (value !== undefined) out[key] = value
  for (const [key, value] of Object.entries(properties ?? {})) out[property + key] = value
  return out
}

function changeOf(values: Values): Change {
  const out: Change = {}
  for (const [key, value] of Object.entries(values)) {
    if (key === "title" || key === "body") out[key] = String(value)
    else out.properties = { ...out.properties, [key.slice(property.length)]: value }
  }
  return out
}

function valueIn(item: Entity, key: string): unknown {
  if (key === "title") return item.title
  if (key === "body") return item.body ?? ""
  const properties: Record<string, unknown> = "properties" in item ? { ...item.properties } : {}
  return properties[key.slice(property.length)] ?? null
}

const plain = (key: string, value: unknown) => (key === "title" && typeof value === "string" ? value.trim() : (value ?? null))
const same = (key: string, a: unknown, b: unknown) => JSON.stringify(plain(key, a)) === JSON.stringify(plain(key, b))
const isEmpty = (values: Values | Sent) => Object.keys(values).length === 0
const without = (values: Values, drop: (key: string) => boolean): Values =>
  Object.fromEntries(Object.entries(values).filter(([key]) => !drop(key)))

function fingerprint(key: string, value: unknown): number {
  let a = 0xdeadbeef
  let b = 0x41c6ce57
  for (const letter of JSON.stringify(plain(key, value))) {
    const code = letter.charCodeAt(0)
    a = Math.imul(a ^ code, 2654435761)
    b = Math.imul(b ^ code, 1597334677)
  }
  a = Math.imul(a ^ (a >>> 16), 2246822507) ^ Math.imul(b ^ (b >>> 13), 3266489909)
  b = Math.imul(b ^ (b >>> 16), 2246822507) ^ Math.imul(a ^ (a >>> 13), 3266489909)
  return 4294967296 * (2097151 & b) + (a >>> 0)
}

function withSent(sent: Sent, change: Values): Sent {
  const out = { ...sent }
  for (const [key, value] of Object.entries(change)) out[key] = [...(out[key] ?? []), fingerprint(key, value)].slice(-sentKept)
  return out
}

function unmade(id: string, type: Entity["type"], parent_id?: string): Entity {
  const now = new Date().toISOString()
  return { id, type, parent_id, title: "", body: "", properties: {}, metadata: {}, version: 0, created_at: now, updated_at: now } as Entity
}

export class Edits {
  state: SaveState = { is: "saved" }
  replaced = 0
  changes = 0
  watched = 0

  private known: Entity | undefined
  private version = 0
  private base: Values = {}
  private pending: Values = {}
  private sending: Values = {}
  private sent: Sent = {}
  private typed: Values = {}
  private name = ""
  private type: Draft["type"] = ""
  private running: Promise<void> | undefined
  private newer: Entity | undefined
  private waiting: { draft: Draft; taken: () => void }[] = []
  private hurry = false
  private tries = 0
  private timer: ReturnType<typeof setTimeout> | undefined
  private firstEditAt = 0
  private kept = true
  private drops = 0
  private readonly listeners = new Set<() => void>()

  constructor(
    readonly id: string,
    private readonly server: Server,
    private readonly shelf: Shelf,
    private readonly saved: (item: Entity, change: Change, isNew: boolean) => void = () => {},
  ) {}

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)
    return () => void this.listeners.delete(listener)
  }

  current = () => this.changes

  get unsaved() {
    return !isEmpty(this.pending) || !isEmpty(this.sending)
  }

  get item() {
    return this.known
  }

  get opened() {
    return this.known !== undefined
  }

  get isNew() {
    return this.known?.version === 0
  }

  get idle() {
    return !this.unsaved && !this.running && this.waiting.length === 0 && this.watched === 0
  }

  get kind() {
    return this.known?.type ?? this.type
  }

  get onlyInMemory() {
    return this.unsaved && !this.kept
  }

  get label() {
    const title = this.text("title").trim()
    return title || this.name
  }

  text(field: "title" | "body"): string {
    const value = this.value(field)
    return typeof value === "string" ? value : ""
  }

  value(key: string): unknown {
    if (key in this.pending) return this.pending[key]
    if (key in this.sending) return this.sending[key]
    const theirs = this.known && valueIn(this.known, key)
    return key in this.typed && same(key, this.typed[key], theirs) ? this.typed[key] : theirs
  }

  over<T extends Entity>(item: T): T {
    const { properties = {}, ...text } = this.mine()
    const own = "properties" in item ? item.properties : {}
    const all = Object.entries({ ...own, ...properties }).filter(([, value]) => value !== null)
    return { ...item, ...text, properties: Object.fromEntries(all) }
  }

  mine(): Change {
    return changeOf({ ...this.sending, ...this.pending })
  }

  everythingUnsaved(): Change[] {
    return [this.mine(), ...this.waiting.map(({ draft }) => changeOf(draft.mine))]
  }

  begin(type: Entity["type"], change: Change, parent?: string) {
    this.known = unmade(this.id, type, parent)
    this.edit(change, { hold: true })
  }

  restore(draft: Draft, taken: () => void) {
    if (this.unsaved || this.running) {
      this.waiting.push({ draft, taken })
      return
    }
    this.name ||= draft.name
    this.type ||= draft.type
    this.pending = draft.mine
    this.base = draft.base
    this.sent = draft.sent
    this.version = Math.max(this.version, draft.version)
    if (draft.version === 0 && draft.type) this.known ??= unmade(draft.id, draft.type, draft.parent)
    this.set({ is: "editing" })
    if (this.known) this.meet(this.known)
    this.replaced++
    this.keep()
    taken()
    this.tell()
  }

  edit(change: Change, { hold = false }: { hold?: boolean } = {}) {
    const values = valuesOf(change)
    this.typed = { ...this.typed, ...values }
    for (const key of Object.keys(values)) {
      if (!(key in this.base) && this.known) this.base = { ...this.base, [key]: valueIn(this.known, key) }
    }
    this.pending = { ...this.pending, ...values }
    if (this.known && this.known.version >= this.version && !this.running && isEmpty(this.sent) && this.state.is !== "conflict") {
      const known = this.known
      this.pending = without(this.pending, (key) => same(key, this.pending[key], valueIn(known, key)))
    }
    this.keep()
    if (this.state.is === "conflict" || this.state.is === "gone" || this.state.is === "saving") return this.tell()
    if (!this.unsaved) return this.settle()
    if (this.state.is === "failed" && this.state.again) return this.tell()
    this.set({ is: "editing" })
    if (hold) return
    this.firstEditAt ||= Date.now()
    this.after(Math.max(0, Math.min(wait, this.firstEditAt + longest - Date.now())))
  }

  seen(item: Entity) {
    if (this.known && item.version <= this.known.version) return
    if (this.running) {
      if (!this.newer || item.version > this.newer.version) this.newer = item
      return
    }
    this.meet(item)
  }

  async flush(): Promise<void> {
    this.stopTimer()
    if (this.running) {
      this.hurry = true
      return this.running
    }
    if (!this.unsaved || this.state.is === "conflict" || this.state.is === "gone") return
    this.running = this.send().finally(() => {
      this.running = undefined
      const newer = this.newer
      this.newer = undefined
      if (newer) this.seen(newer)
      this.next()
    })
    return this.running
  }

  wake() {
    if (this.state.is !== "failed" || !this.state.again) return
    this.tries = 0
    void this.flush()
  }

  keepMine(): Promise<void> {
    if (this.state.is !== "conflict") return Promise.resolve()
    this.adopt(this.state.theirs)
    this.set({ is: "editing" })
    return this.flush()
  }

  useTheirs(): Change {
    const dropped = this.mine()
    if (this.state.is !== "conflict") return {}
    const { theirs } = this.state
    this.pending = {}
    this.adopt(theirs)
    this.typed = {}
    this.replaced++
    this.settle()
    return dropped
  }

  rewrite(change: Change, how?: { hold?: boolean }) {
    this.asShown(() => this.edit(change, how))
    this.tell()
  }

  takeBack(key: "title" | "body") {
    this.asShown(() => {
      this.pending = without(this.pending, (k) => k === key)
      this.typed = without(this.typed, (k) => k === key)
    })
    this.keep()
    if (!this.unsaved && !this.running && this.state.is !== "saved") return this.settle()
    this.tell()
  }

  drop() {
    this.stopTimer()
    this.drops++
    this.asShown(() => {
      this.pending = {}
      this.sending = {}
      this.typed = {}
    })
    this.sent = {}
    this.base = {}
    this.keep()
    this.set({ is: "saved" })
  }

  keep() {
    if (!this.unsaved) {
      this.base = {}
      this.kept = true
      this.shelf.clear(this.id)
      return
    }
    const mine = { ...this.sending, ...this.pending }
    const base = without(this.base, (key) => !(key in mine))
    const name = this.label
    this.kept = this.shelf.put({
      id: this.id,
      type: this.kind,
      parent: this.known?.parent_id,
      name,
      mine,
      base,
      sent: this.sent,
      version: this.version,
      at: Date.now(),
    })
  }

  private async send() {
    for (let turn = 0; ;) {
      this.hurry = false
      this.firstEditAt = 0
      this.set({ is: "saving" })
      const change = this.pending
      const drops = this.drops
      this.pending = {}
      this.sending = change
      try {
        if (!this.known) {
          const item = await this.server.read(this.id)
          this.pending = this.drops === drops ? { ...change, ...this.pending } : this.pending
          this.sending = {}
          if (this.clashesWith(item)) return
          this.buildOn(item)
          if (!this.unsaved) return this.settle()
          continue
        }
        const { isNew } = this
        this.sent = withSent(this.sent, change)
        this.keep()
        const saved = await this.server.save(this.id, changeOf(change), this.version, this.known)
        const missed =
          isNew && this.drops === drops ? words.filter((key) => key in change && !same(key, change[key], valueIn(saved, key))) : []
        this.asShown(() => {
          this.known = saved
          this.sending = {}
          this.pending = { ...Object.fromEntries(missed.map((key) => [key, change[key]])), ...this.pending }
        })
        this.buildOn(saved)
        this.tries = 0
        this.saved(saved, changeOf(change), isNew)
        if (!this.unsaved) return this.settle()
        if (this.hurry || missed.length > 0) continue
        this.set({ is: "editing" })
        this.after(wait)
        return
      } catch (err) {
        if (this.drops === drops) this.pending = { ...change, ...this.pending }
        this.sending = {}
        if (!this.unsaved) return this.settle()
        const { failure, why } = this.server.explain(err)
        if (failure === "conflict") {
          const met = await this.reread()
          if (met === "conflict") return
          if (met === "saved") return this.settle()
          if (met === "rebased" && ++turn < rebases) continue
        }
        if (failure === "gone") {
          this.keep()
          return this.set({ is: "gone" })
        }
        return this.fail(why, failure !== "refused")
      }
    }
  }

  private async reread(): Promise<"conflict" | "saved" | "rebased" | "unread"> {
    let theirs: Entity
    try {
      theirs = await this.server.read(this.id)
    } catch {
      return "unread"
    }
    if (this.clashesWith(theirs)) return "conflict"
    this.buildOn(theirs)
    return this.unsaved ? "rebased" : "saved"
  }

  private clashesWith(theirs: Entity): boolean {
    return this.asShown(() => {
      this.known = theirs
      return this.clashes(theirs)
    })
  }

  private clashes(theirs: Entity): boolean {
    if (theirs.version < this.version) return false
    const mayStillLand = (key: string) => key in this.sent && theirs.version === this.version
    this.pending = without(this.pending, (key) => same(key, this.pending[key], valueIn(theirs, key)) && !mayStillLand(key))
    const mine = (key: string) => this.sent[key]?.includes(fingerprint(key, valueIn(theirs, key)))
    const changedThere = (key: string) =>
      key in this.pending && key in this.base && !same(key, this.base[key], valueIn(theirs, key)) && !mine(key)
    if (place in this.pending && placeAndStatus.some(changedThere))
      this.pending = without(this.pending, (key) => placeAndStatus.includes(key))
    const clash = words.some(changedThere)
    this.keep()
    if (clash) this.set({ is: "conflict", theirs })
    return clash
  }

  private meet(item: Entity) {
    if (!this.known) this.name = item.title
    if (!this.clashesWith(item)) {
      if (item.version >= this.version) this.buildOn(item)
      if (!this.unsaved) {
        if (this.state.is !== "saved") this.settle()
      } else if (this.state.is === "conflict" || this.state.is === "gone") {
        this.set({ is: "editing" })
        this.after(wait)
      }
    }
    this.tell()
  }

  private asShown<T>(change: () => T): T {
    const before = words.map((key) => this.text(key))
    const out = change()
    if (words.some((key, i) => this.text(key) !== before[i])) this.replaced++
    return out
  }

  private adopt(item: Entity) {
    this.asShown(() => (this.known = item))
    this.buildOn(item)
  }

  private buildOn(item: Entity) {
    if (item.version !== this.version) this.sent = {}
    this.version = item.version
    this.base = Object.fromEntries(Object.keys(this.pending).map((key) => [key, valueIn(item, key)]))
    this.keep()
  }

  private next() {
    if (this.unsaved || this.running) return
    const next = this.waiting.shift()
    if (!next) return
    this.restore(next.draft, next.taken)
    if (this.unsaved) void this.flush()
    else this.next()
  }

  private settle() {
    this.tries = 0
    this.stopTimer()
    this.set({ is: "saved" })
    this.next()
  }

  private fail(why: string, again: boolean) {
    this.tries++
    this.keep()
    this.set({ is: "failed", why, tries: this.tries, again })
    if (again) this.after(Math.min(lastRetry, firstRetry * 2 ** (this.tries - 1)))
  }

  private after(ms: number) {
    this.stopTimer()
    this.timer = setTimeout(() => void this.flush(), ms)
  }

  private stopTimer() {
    clearTimeout(this.timer)
    this.timer = undefined
  }

  private set(state: SaveState) {
    this.state = state
    this.tell()
  }

  private tell() {
    this.changes++
    this.listeners.forEach((l) => l())
  }
}
