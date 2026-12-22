import type { Entity } from "@/api/schema"
import { SaveIndicator, SaveNotice } from "@/components/saving"
import { useEdits } from "@/lib/editing"
import { BodyEditor } from "./lazy-editor"

export function EntityNotes({ entity, placeholder }: { entity: Entity; placeholder?: string }) {
  const edits = useEdits(entity)
  return (
    <div className="relative">
      <span className="absolute -top-6 right-0">
        <SaveIndicator edits={edits} quiet />
      </span>
      <SaveNotice edits={edits} className="mb-3" />
      <BodyEditor edits={edits} placeholder={placeholder} />
    </div>
  )
}
