import { useQueryClient } from "@tanstack/react-query"
import { useCallback } from "react"
import { toast } from "sonner"
import { restoreDeleted, useDeleteEntity } from "@/api/hooks"
import type { Entity } from "@/api/schema"
import { counted } from "@/lib/utils"

function andInside(inside: number) {
  if (inside === 0) return ""
  return inside === 1 ? " and the item in it" : ` and the ${counted(inside)} items in it`
}

const soon = 400

export function useRemove() {
  const qc = useQueryClient()
  const { mutateAsync } = useDeleteEntity()
  return useCallback(
    async (item: Pick<Entity, "id" | "type" | "title">, then?: () => void) => {
      const name = `“${item.title || "Untitled"}”`
      let slow: string | number | undefined
      const waiting = setTimeout(() => (slow = toast.loading(`Deleting ${name}…`)), soon)
      const deleted = await mutateAsync(item).catch(() => undefined)
      clearTimeout(waiting)
      if (slow !== undefined) toast.dismiss(slow)
      if (!deleted) return
      const { inside } = deleted
      then?.()
      toast(`Deleted ${name}${andInside(inside)}`, {
        duration: inside ? 15_000 : 8_000,
        action: { label: "Undo", onClick: () => void restoreDeleted(qc, item) },
      })
    },
    [mutateAsync, qc],
  )
}
