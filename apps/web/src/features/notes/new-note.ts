import { useNavigate } from "@tanstack/react-router"
import { useCallback } from "react"
import { useCreateEntity } from "@/api/hooks"

type Typed = { id?: string; title: string; body: string; enter: boolean }

let typed: Typed | null = null
let stopListening: (() => void) | null = null
let creating = false

function listen() {
  stopListening?.()
  typed = { title: "", body: "", enter: false }
  const focused = document.activeElement
  if (focused instanceof HTMLElement) focused.blur()
  const onKey = (e: KeyboardEvent) => {
    if (!typed || e.ctrlKey || e.metaKey || e.altKey || e.isComposing) return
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
  window.addEventListener("keydown", onKey, true)
  const timeout = window.setTimeout(() => stop(), 10_000)
  const stop = () => {
    window.removeEventListener("keydown", onKey, true)
    window.clearTimeout(timeout)
    stopListening = null
  }
  stopListening = stop
}

export function typedInto(id: string): Typed | null {
  if (typed?.id !== id) return null
  stopListening?.()
  return typed
}

export function useNewNote() {
  const create = useCreateEntity()
  const navigate = useNavigate()
  return useCallback(
    async (parentId?: string) => {
      if (creating) return
      creating = true
      listen()
      void import("./note-page")
      try {
        const note = await create.mutateAsync({ type: "note", title: "", body: "", parent_id: parentId })
        if (typed) typed.id = note.id
        await navigate({ to: "/notes/$noteId", params: { noteId: note.id }, search: { focus: "title" } })
        return note
      } catch (err) {
        stopListening?.()
        typed = null
        throw err
      } finally {
        creating = false
      }
    },
    [create, navigate],
  )
}
