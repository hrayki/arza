import { RotateCw } from "lucide-react"
import { Unreachable } from "@/api/client"
import { Button } from "@/components/ui/button"

export function Unanswered({ error, source, trying, onAgain }: { error: Error; source: string; trying: boolean; onAgain: () => void }) {
  const ours = error instanceof Unreachable
  return (
    <div role="alert" className="flex flex-col items-start gap-3 p-4 text-sm">
      <p>
        {ours ? error.message : `${source} can't be reached right now`}.
        {!ours && <span className="block text-xs text-muted-foreground">{error.message}</span>}
      </p>
      <Button size="sm" variant="outline" disabled={trying} onClick={onAgain}>
        <RotateCw className={trying ? "size-3.5 animate-spin" : "size-3.5"} /> Try again
      </Button>
    </div>
  )
}
