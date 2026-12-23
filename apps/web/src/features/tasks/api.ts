import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query"
import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import type { TaskEntity, TaskProperties, TaskWhen } from "@/api/schema"
import { repeatUnit } from "@/features/calendar/events"
import { dayName } from "@/lib/dates"
import { useToday } from "@/lib/today"
import { deviceZone } from "@/lib/zone"

export type TaskGroup = TaskWhen | "done"

const page = 100

export const isDone = (t: Pick<TaskEntity, "properties">) => t.properties.done === true

export function useTasks(group: TaskGroup) {
  const today = useToday()
  const { data, hasNextPage, isFetchingNextPage, fetchNextPage } = useInfiniteQuery({
    queryKey: [...keys.tasks, group, group === "done" ? "" : today],
    placeholderData: keepPreviousData,
    initialPageParam: 0,
    queryFn: ({ pageParam }) => {
      const which = group === "done" ? { done: true } : { when: group }
      return unwrap(api.GET("/api/v1/tasks", { params: { query: { ...which, tz: deviceZone(), limit: page, offset: pageParam } } }))
    },
    getNextPageParam: (last, pages) => {
      const loaded = pages.reduce((n, p) => n + p.tasks.length, 0)
      return last.tasks.length > 0 && loaded < last.total ? loaded : undefined
    },
  })
  const tasks = useMemo(() => [...new Map(data?.pages.flatMap((p) => p.tasks).map((t) => [t.id, t])).values()], [data])
  return {
    tasks,
    total: data?.pages.at(-1)?.total,
    loadMore: () => {
      if (hasNextPage && !isFetchingNextPage) void fetchNextPage()
    },
  }
}

export const dueLabel = (due: string, time?: string) => (time ? `${dayName(due)} ${time}` : dayName(due))

export const repeatLabel = ({ repeat, repeat_every: every = 1 }: TaskProperties) => {
  if (!repeat) return ""
  return every === 1 ? `Every ${repeatUnit[repeat]}` : `Every ${every} ${repeatUnit[repeat]}s`
}
