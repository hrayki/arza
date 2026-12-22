import { useInfiniteQuery } from "@tanstack/react-query"
import { differenceInCalendarDays, format, parseISO } from "date-fns"
import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { TaskEntity, TaskProperties } from "@/api/schema"
import { repeatUnit } from "@/features/calendar/events"

export type TaskView = "upcoming" | "done"

const page = 100

export const isDone = (t: Pick<TaskEntity, "properties">) => t.properties.done === true

export const ymd = (d: Date) => format(d, "yyyy-MM-dd")

export function useTasks(view: TaskView) {
  const { data, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: [...keys.tasks, view],
    initialPageParam: 0,
    queryFn: ({ pageParam }) =>
      unwrap(api.GET("/api/v1/tasks", { params: { query: { done: view === "done", limit: page, offset: pageParam } } })),
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.tasks.length, 0)
      return last.tasks.length > 0 && loaded < last.total ? loaded : undefined
    },
  })
  const tasks = useMemo(() => [...new Map(data?.pages.flatMap((p) => p.tasks).map((t) => [t.id, t])).values()], [data])
  return {
    tasks,
    total: data?.pages.at(-1)?.total,
    more: hasNextPage,
    loadMore: () => {
      if (hasNextPage && !isFetchingNextPage) void fetchNextPage()
    },
  }
}

export function dueLabel(due: string, time?: string, today = ymd(new Date())) {
  const d = parseISO(due)
  const from = parseISO(today)
  const diff = differenceInCalendarDays(d, from)
  let s: string
  if (diff === 0) s = "Today"
  else if (diff === 1) s = "Tomorrow"
  else if (diff === -1) s = "Yesterday"
  else if (diff < -1 && diff > -7) s = `${-diff} days ago`
  else if (diff > 1 && diff < 7) s = format(d, "EEEE")
  else if (d.getFullYear() === from.getFullYear()) s = format(d, "MMM d")
  else s = format(d, "MMM d, yyyy")
  return time ? `${s} ${time}` : s
}

export const repeatLabel = ({ repeat, repeat_every: every = 1 }: TaskProperties) => {
  if (!repeat) return ""
  return every === 1 ? `Every ${repeatUnit[repeat]}` : `Every ${every} ${repeatUnit[repeat]}s`
}
