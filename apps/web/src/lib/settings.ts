import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect } from "react"
import { api, unwrap } from "@/api/client"
import { keys, refresh } from "@/api/keys"
import type { SettingsChange } from "@/api/schema"

export const deviceTimeZone = Intl.DateTimeFormat().resolvedOptions().timeZone

export function useSettings() {
  return useQuery({ queryKey: keys.settings, queryFn: () => unwrap(api.GET("/api/v1/settings")) })
}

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
    if (unset && deviceTimeZone) mutate({ time_zone: deviceTimeZone })
  }, [unset, mutate])
}

const clock = (zone: string) => new Intl.DateTimeFormat("en", { timeZone: zone, dateStyle: "short", timeStyle: "short" })

export function sameClock(a: string, b: string, from = Date.now()) {
  const month = 30 * 24 * 60 * 60_000
  try {
    const [one, other] = [clock(a), clock(b)]
    return Array.from({ length: 12 }, (_, i) => new Date(from + i * month)).every((at) => one.format(at) === other.format(at))
  } catch {
    return true
  }
}
