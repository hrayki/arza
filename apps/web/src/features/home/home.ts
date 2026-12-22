import { queryOptions, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useMemo } from "react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import { deviceTimeZone } from "@/lib/settings"
import { useMinute } from "@/lib/today"
import { useActedHome } from "./acting"
import { planOf } from "./day"
import { toRead, upNext } from "./shown"

const homeQuery = queryOptions({
  queryKey: keys.home,
  queryFn: () => unwrap(api.GET("/api/v1/home", { params: { query: { tz: deviceTimeZone } } })),
})

export function useHome() {
  const qc = useQueryClient()
  const { data, isError, fetchStatus, dataUpdatedAt } = useQuery(homeQuery)
  const now = useMinute()
  const acted = useActedHome(data)
  const home = useMemo(
    () => acted && { ...acted, plan: planOf(acted, now), to_read: toRead(acted), up_next: upNext(acted.up_next) },
    [acted, now],
  )
  const day = home?.plan.day
  const answered = data?.date
  useEffect(() => {
    if (day && answered && day !== answered) void qc.invalidateQueries({ queryKey: keys.home })
  }, [qc, day, answered, now])
  const empty = home?.empty === true && home.schedule.length === 0
  return { home, empty, asOf: isError || fetchStatus === "paused" ? dataUpdatedAt : undefined }
}

export type ShownHome = NonNullable<ReturnType<typeof useHome>["home"]>
