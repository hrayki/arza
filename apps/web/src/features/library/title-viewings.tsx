import { Check } from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { useLogViewings } from "./api"

export function LogViewingButton({ ids, verb, small, main }: { ids: string[]; verb: string; small?: boolean; main?: boolean }) {
  const log = useLogViewings()
  const submit = () =>
    log.mutate(
      { ids },
      {
        onSuccess: () => {
          toast.success(`Marked ${verb}`)
        },
      },
    )
  return (
    <div className={cn("flex", main && "w-full")}>
      <Button
        size={main ? "default" : "sm"}
        variant={main ? "default" : "outline"}
        className={cn(small && "h-7", main && "flex-1")}
        disabled={log.isPending}
        onClick={submit}
      >
        <Check className="size-3.5" />
        Mark {verb}
      </Button>
    </div>
  )
}
