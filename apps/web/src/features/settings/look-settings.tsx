import { lazy, Suspense, useState } from "react"
import { Button } from "@/components/ui/button"
import { SegmentedControl, Select } from "@/components/ui/select"
import { useIsMobile } from "@/lib/use-mobile"
import { useChangeSettings, useSettings } from "@/lib/settings"
import { setTheme, themeChoices, useTheme } from "@/lib/theme"
import { deviceZone } from "@/lib/zone"
import { Part, Row } from "./row"

const Shortcuts = lazy(() => import("@/components/shortcuts").then((m) => ({ default: m.Shortcuts })))

export function Look() {
  const { preference } = useTheme()
  const phone = useIsMobile()
  const [keys, setKeys] = useState(false)
  return (
    <Part id="look">
      <Row
        id="theme"
        detail="On this browser. Automatic follows your device."
        action={<SegmentedControl value={preference} onChange={setTheme} options={themeChoices} aria-label="Theme" />}
      />
      <TimeZone />
      {!phone && (
        <Row
          id="keyboard"
          detail="Press ? on any page to see them."
          action={
            <Button size="sm" variant="outline" onClick={() => setKeys(true)}>
              Show them
            </Button>
          }
        >
          <Suspense>{keys && <Shortcuts onClose={() => setKeys(false)} />}</Suspense>
        </Row>
      )}
    </Part>
  )
}

const zones = (() => {
  const all = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : []
  return [...new Set(["UTC", ...all, deviceZone()])].filter(Boolean)
})()

const zoneName = (z: string) => z.replace(/_/g, " ").replace(/\//g, " / ")

function TimeZone() {
  const { data } = useSettings()
  const set = useChangeSettings()
  const zone = data?.time_zone ?? ""
  return (
    <Row
      id="time-zone"
      detail={
        zone && zone !== deviceZone() ? (
          <>
            Reminders come at their time here. This device is in {zoneName(deviceZone())}.{" "}
            <button
              className="relative text-foreground underline underline-offset-2 max-md:before:absolute max-md:before:-inset-3"
              onClick={() => set.mutate({ time_zone: deviceZone() })}
            >
              Use it
            </button>
          </>
        ) : (
          "Reminders come at their time here."
        )
      }
      action={
        <Select
          key={zone ? "set" : "unset"}
          value={zone}
          onChange={(z) => z && set.mutate({ time_zone: z })}
          options={zones.map((z) => ({ value: z, label: zoneName(z) }))}
          placeholder="Not set"
          size="sm"
          align="end"
          className="max-w-64"
          aria-label="Time zone"
        />
      }
    />
  )
}
