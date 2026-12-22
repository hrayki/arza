import { useQueryClient } from "@tanstack/react-query"
import { useMemo } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keepItem, refresh } from "@/api/keys"
import type { Entity, NewEntity } from "@/api/schema"
import { useNewNote } from "@/features/notes/new-note"
import { dueLabel, repeatLabel } from "@/features/tasks/api"
import { parseQuickAdd } from "@/features/tasks/quick-add"
import { create } from "@/lib/editing"
import { useOpenEntity } from "@/lib/open-entity"

export type Adding = {
  task: (typed: string) => void
  note: (title: string) => void
  folder: (title: string) => void
  article: (link: string) => void
  confirm: (made: Entity, about?: string) => void
}

export function useAdding(): Adding {
  const qc = useQueryClient()
  const openEntity = useOpenEntity()
  const newNote = useNewNote()
  return useMemo(() => {
    const open = (item: Entity) => ({ label: "Open", onClick: () => void openEntity(item) })
    const keep = (item: Entity) => {
      keepItem(qc, item)
      refresh(qc, item.type)
    }
    const confirm = (made: Entity, about?: string) =>
      void toast.success(`Added “${made.title || "Untitled"}”`, { description: about, action: open(made) })
    const failed = (what: string, err: unknown, again: () => void, id?: string | number) =>
      toast.error(what, {
        id,
        description: err instanceof Error ? err.message : undefined,
        duration: Infinity,
        action: { label: "Try again", onClick: again },
        closeButton: true,
      })

    const add = async (item: NewEntity, about?: string) => {
      const made = await create(item)
      if (made) confirm(made, about)
    }

    const article = async (link: string) => {
      const saving = toast.loading("Saving the article…", { description: link })
      try {
        const { entity, existed } = await unwrap(api.POST("/api/v1/catalog/add", { body: { kind: "article", provider_id: link } }))
        keep(entity)
        if (!existed) return void toast.success(`Saved “${entity.title}”`, { id: saving, description: undefined, action: open(entity) })
        toast.success("You already saved this one", { id: saving, description: undefined })
        await openEntity(entity)
      } catch (err) {
        failed("The article wasn't saved", err, () => void article(link), saving)
      }
    }

    return {
      confirm,
      article: (link) => void article(link),
      note: (title) => void newNote(undefined, { title, body: "" }),
      folder: (title) => void add({ type: "folder", title }),
      task: (typed) => {
        const task = parseQuickAdd(typed)
        const { due_date, due_time } = task.properties
        const about = [due_date && dueLabel(due_date, due_time), repeatLabel(task.properties)].filter(Boolean).join(" · ")
        void add({ type: "task", ...task }, about || undefined)
      },
    }
  }, [qc, openEntity, newNote])
}
