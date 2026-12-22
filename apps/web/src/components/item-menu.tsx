import type { Entity } from "@/api/schema"
import { useAILock } from "@/api/hooks"
import type { MenuParts } from "@/components/ui/menu-parts"
import { useRemove } from "@/lib/remove"

export function HideOrDelete({ parts: P, item, gone }: { parts: MenuParts; item: Entity; gone?: () => void }) {
  const aiLock = useAILock()
  const remove = useRemove()
  return (
    <>
      <P.Item onSelect={() => aiLock.mutate({ id: item.id, locked: !item.locked })}>{item.locked ? "Show to AI" : "Hide from AI"}</P.Item>
      <P.Separator />
      <P.Item variant="destructive" onSelect={() => void remove(item, gone)}>
        Delete
      </P.Item>
    </>
  )
}
