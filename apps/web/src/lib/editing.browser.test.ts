import { answer } from "../../test/server"
import { QueryClient } from "@tanstack/react-query"
import { expect, test, vi } from "vitest"
import { keys } from "@/api/keys"
import type { Entity } from "@/api/schema"
import { hasUnsaved, resumeEditing, startEditing } from "./editing"

const id = "01a29c91-3412-76ea-902d-431fd1e1770b"
const at = "2026-03-01T12:00:00Z"
const note = { id, type: "note", title: "Trip", body: "Pack", properties: {}, metadata: {}, version: 3, created_at: at, updated_at: at }
const unsaved = { id, type: "note", name: "Trip", mine: { body: "Pack socks" }, base: { body: "Pack" }, version: 3, at: 1 }

function openTab(name: string) {
  return new Promise<() => void>((opened) => {
    void navigator.locks.request(`arza.tab.${name}`, () => new Promise<void>((close) => opened(close)))
  })
}

test("words another open tab hasn't saved are left to it, and saved here once it is closed", async () => {
  const qc = new QueryClient()
  answer(`GET /api/v1/entities/${id}`, { entity: note, relations: [] })
  answer(`PATCH /api/v1/entities/${id}`, { ...note, body: "Pack socks", version: 4 })
  startEditing(qc)
  const close = await openTab("other")
  localStorage.setItem(`arza.unsaved.${id}.other`, JSON.stringify(unsaved))

  resumeEditing()
  await navigator.locks.query()
  expect(hasUnsaved()).toBe(false)
  expect(localStorage.getItem(`arza.unsaved.${id}.other`)).not.toBeNull()

  close()
  await vi.waitFor(() => expect(qc.getQueryData<Entity>(keys.entity(id))?.body).toBe("Pack socks"))
  expect(Object.keys(localStorage)).toEqual([])
})
