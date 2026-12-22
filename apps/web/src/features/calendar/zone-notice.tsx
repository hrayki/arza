import { Button } from "@/components/ui/button"
import { deviceTimeZone, sameClock, useChangeSettings, useSettings } from "@/lib/settings"
import { stored } from "@/lib/stored"

const answered = stored("arza.zone.answered", (kept) => (typeof kept === "string" ? kept : ""))

const cityOf = (zone: string) => zone.split("/").pop()?.replaceAll("_", " ") ?? zone

export function ZoneNotice() {
  const { data } = useSettings()
  const change = useChangeSettings()
  const setting = data?.time_zone
  const question = `${deviceTimeZone} ${setting}`
  const known = answered.use() === question
  if (!setting || !deviceTimeZone || known || sameClock(setting, deviceTimeZone)) return null
  return (
    <div role="status" className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted-foreground">
      <span className="min-w-0">
        This device is on {cityOf(deviceTimeZone)} time. Home, your AI and reminders go by {cityOf(setting)} time.
      </span>
      <span className="flex gap-2">
        <Button size="sm" variant="outline" disabled={change.isPending} onClick={() => change.mutate({ time_zone: deviceTimeZone })}>
          Use {cityOf(deviceTimeZone)}
        </Button>
        <Button size="sm" variant="ghost" onClick={() => answered.set(question)}>
          Keep {cityOf(setting)}
        </Button>
      </span>
    </div>
  )
}
