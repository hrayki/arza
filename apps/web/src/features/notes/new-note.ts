import { useNavigate } from "@tanstack/react-router"
import { useCallback } from "react"
import { toast } from "sonner"
import { useCreateEntity } from "@/api/hooks"
import type { Entity } from "@/api/schema"
import { preloadEditor } from "@/features/editor/lazy-editor"
import { create as keepAndCreate } from "@/lib/editing"
import { newId } from "@/lib/new-id"
import { useOpenEntity } from "@/lib/open-entity"

type Typed = { id?: string; title: string; body: string; enter: boolean }

let typed: Typed | null = null
let stopListening: (() => void) | null = null
let creating: Promise<void> | undefined
let lastKeyAt = 0

const pause = 1_000

async function doneTyping() {
  for (let left = pause; stopListening && left > 0; left = lastKeyAt + pause - Date.now()) await new Promise((r) => setTimeout(r, left))
}

function listen(titled: boolean) {
  stopListening?.()
  typed = { title: "", body: "", enter: titled }
  lastKeyAt = Date.now()
  const focused = document.activeElement
  if (focused instanceof HTMLElement) focused.blur()
  const onKey = (e: KeyboardEvent) => {
    if (!typed || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return
    lastKeyAt = Date.now()
    const field = typed.enter ? "body" : "title"
    if (e.key === "Enter") {
      if (typed.enter) typed.body += "\n"
      typed.enter = true
    } else if (e.key === "Backspace") {
      if (typed.enter && !typed.body) typed.enter = false
      else typed[field] = typed[field].slice(0, -1)
    } else if (e.key.length === 1) {
      typed[field] += e.key
    } else return
    e.preventDefault()
    e.stopPropagation()
  }
  const stop = () => {
    window.removeEventListener("keydown", onKey, true)
    window.removeEventListener("pointerdown", stop, true)
    window.clearTimeout(timeout)
    stopListening = null
  }
  window.addEventListener("keydown", onKey, true)
  window.addEventListener("pointerdown", stop, true)
  const timeout = window.setTimeout(stop, 10_000)
  stopListening = stop
}

export const typedPastTitle = (id: string) => typed?.id === id && typed.enter

export function takeTyped(id: string): Pick<Typed, "title" | "body"> | null {
  if (typed?.id !== id) return null
  const taken = typed
  stopListening?.()
  typed = null
  return taken
}

export type NewNote = (parentId?: string, start?: { title: string; body: string }) => Promise<void>

export function useNewNote(): NewNote {
  const { mutateAsync: create } = useCreateEntity({ quiet: true })
  const openEntity = useOpenEntity()
  const navigate = useNavigate()
  return useCallback(
    async function newNote(parentId?: string, start: { title: string; body: string } = { title: "", body: "" }): Promise<void> {
      if (creating && !start.title) return
      await creating
      const blank = { id: newId(), type: "note", parent_id: parentId } as const
      const open = async (note: Entity) => {
        if (typed) typed.id = note.id
        await navigate({ to: "/notes/$noteId", params: { noteId: note.id }, search: { focus: "title" } })
      }
      const keep = async (why: unknown) => {
        await doneTyping()
        stopListening?.()
        const words = { title: start.title + (typed?.title ?? ""), body: start.body + (typed?.body ?? "") }
        typed = null
        if (!words.title && !words.body) {
          toast.error("The note couldn't be made", {
            description: why instanceof Error ? why.message : undefined,
            action: { label: "Try again", onClick: () => void newNote(parentId) },
          })
          return
        }
        void keepAndCreate({ ...blank, ...words }).then((note) => {
          if (note)
            toast.success(`Added “${note.title || "Untitled"}”`, { action: { label: "Open", onClick: () => void openEntity(note) } })
        })
      }
      listen(Boolean(start.title))
      const ready = Promise.all([import("./note-page"), preloadEditor()]).catch(() => undefined)
      creating = create({ ...blank, ...start })
        .then(async (note) => {
          await ready
          await open(note)
        })
        .catch(keep)
        .finally(() => (creating = undefined))
      return creating
    },
    [create, navigate, openEntity],
  )
}
