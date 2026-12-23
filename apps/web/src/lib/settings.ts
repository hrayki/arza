import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect } from "react"
import { api, unwrap } from "@/api/client"
import { keys, refresh } from "@/api/keys"
import type { SettingsChange } from "@/api/schema"
import { deviceZone } from "@/lib/zone"

export function useSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: () => unwrap(api.GET("/api/v1/settings")) })
}

export const useOwnersZone = () => useSettings().data?.time_zone ?? deviceZone()

export function useChangeSettings(quiet = false) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (change: SettingsChange) => unwrap(api.PATCH("/api/v1/settings", { body: change })),
    onSuccess: () => refresh(qc, "settings"),
    meta: { quiet },
  })
}

export function useDefaultTimeZone() {
  const { data, isSuccess } = useSettings()
  const { mutate } = useChangeSettings(true)
  const unset = isSuccess && !data?.time_zone
  useEffect(() => {
    if (unset) mutate({ time_zone: deviceZone() })
  }, [unset, mutate])
}
