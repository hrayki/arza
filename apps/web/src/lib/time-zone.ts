import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect } from "react"
import { api, unwrap } from "@/api/client"

const settingsKey = ["settings"] as const

export const deviceTimeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

export function useSettings() {
  return useQuery({ queryKey: settingsKey, queryFn: () => unwrap(api.GET("/api/v1/settings")) })
}

export function useSetTimeZone(quiet = false) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (zone: string) => unwrap(api.PATCH("/api/v1/settings", { body: { key: "time_zone", value: zone } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: settingsKey }),
    meta: { quiet },
  })
}

export function useDefaultTimeZone() {
  const { data, isSuccess } = useSettings()
  const { mutate } = useSetTimeZone(true)
  const unset = isSuccess && !data?.time_zone
  useEffect(() => {
    if (unset && deviceTimeZone) mutate(deviceTimeZone)
  }, [unset, mutate])
}
