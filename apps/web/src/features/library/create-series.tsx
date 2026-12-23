import { useState } from "react"
import { toast } from "sonner"
import type { SeriesKind } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { kindInfo } from "./kinds"
import { useCreateSeries, useSetSeriesItems } from "./series-api"

const seriesKinds: SeriesKind[] = ["book", "movie", "show", "game", "podcast"]

export function CreateSeriesDialog({
  onClose,
  defaultKind,
  initialTitle = "",
  initialItemId,
  onCreated,
}: {
  onClose: () => void
  defaultKind: SeriesKind
  initialTitle?: string
  initialItemId?: string
  onCreated?: (id: string) => void
}) {
  const create = useCreateSeries()
  const setItems = useSetSeriesItems()
  const [title, setTitle] = useState(initialTitle)
  const [kind, setKind] = useState<SeriesKind>(defaultKind)
  const [collapse, setCollapse] = useState(false)

  const submit = async () => {
    if (!title.trim()) return
    const created = await create.mutateAsync({ title: title.trim(), kind, collapse: collapse || undefined })
    if (initialItemId) {
      await setItems.mutateAsync({ id: created.id, items: [{ id: initialItemId, position: 1 }] })
    }
    toast.success(`Made the series “${created.title}”`)
    onClose()
    onCreated?.(created.id)
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>New series</DialogTitle>
        </DialogHeader>
        <div className="space-y-5">
          <Input
            value={title}
            aria-label="Name"
            onChange={(e) => setTitle(e.target.value)}
            placeholder="A Song of Ice and Fire, Pirates of the Caribbean…"
            autoFocus
            onKeyDown={(e) => {
              if (e.key === "Enter") void submit()
            }}
          />
          {!initialItemId && (
            <div className="flex flex-wrap gap-1.5">
              {seriesKinds.map((k) => (
                <Button key={k} type="button" size="sm" variant={kind === k ? "default" : "outline"} onClick={() => setKind(k)}>
                  {kindInfo(k).plural}
                </Button>
              ))}
            </div>
          )}
          <label className="flex items-center justify-between gap-4 text-sm">
            <span>
              Show as one stack on the shelf
              <span className="block text-[13px] text-muted-foreground">
                One card for the series, not one for each {kindInfo(kind).noun}.
              </span>
            </span>
            <Switch checked={collapse} onCheckedChange={setCollapse} />
          </label>
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button disabled={!title.trim() || create.isPending || setItems.isPending} onClick={() => void submit()}>
              Make series
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  )
}
