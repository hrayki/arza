import { useQuery } from "@tanstack/react-query"
import { Link, useRouterState } from "@tanstack/react-router"
import { ChevronRight, Dumbbell } from "lucide-react"
import { api, unwrap } from "@/api/client"
import { IconChip } from "@/components/page"
import { Elapsed } from "./training-page"

export function WorkoutBar() {
  const path = useRouterState({ select: (s) => s.location.pathname })
  const { data = [] } = useQuery({
    queryKey: ["entities", "workout", "rail"],
    queryFn: async () => (await unwrap(api.GET("/api/v1/entities", { params: { query: { type: "workout", limit: 20 } } }))) ?? [],
    refetchInterval: 60_000,
  })
  const active = data.find((w) => w.properties?.started_at && !w.properties?.ended_at)
  if (!active || path === "/health") return null
  return (
    <Link
      to="/health"
      search={{ workout: active.id }}
      className="flex shrink-0 items-center gap-3 border-t bg-background px-4 py-2 print:hidden"
    >
      <IconChip icon={Dumbbell} color="var(--madder)" className="size-8 rounded-md" />
      <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium">{active.title || "Workout"}</span>
        <span className="block text-xs text-muted-foreground">
          In progress · <Elapsed since={String(active.properties?.started_at)} />
        </span>
      </span>
      <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
    </Link>
  )
}
