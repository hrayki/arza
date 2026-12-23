import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import { Button } from "@/components/ui/button"
import { Switch } from "@/components/ui/switch"
import {
  backAfterRestart,
  bare,
  cantUpdate,
  named,
  setUpdateRestarting,
  useUpdateInfo,
  useUpdateRestarting,
} from "@/components/update-button"
import { useChangeSettings, useSettings } from "@/lib/settings"
import { momentInWords, timeOf } from "@/lib/dates"
import { Part, Row } from "./row"

export function ServerSettings() {
  const qc = useQueryClient()
  const { data: info } = useUpdateInfo()
  const restarting = useUpdateRestarting()
  const [checkedAt, setCheckedAt] = useState<Date | null>(null)
  const check = useMutation({
    mutationFn: () => unwrap(api.GET("/api/v1/system/update", { params: { query: { refresh: true } } })),
    onSuccess: (res) => {
      qc.setQueryData(keys.update, res)
      setCheckedAt(new Date())
    },
  })
  const update = useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/system/update")),
    onSuccess: async () => {
      setUpdateRestarting(true)
      if (await backAfterRestart(info?.current_version ?? "")) {
        window.location.reload()
        return
      }
      setUpdateRestarting(false)
      qc.invalidateQueries({ queryKey: keys.update })
      toast.error("Arza hasn't come back yet. Reload the page in a minute.")
    },
  })
  const { data: settings } = useSettings()
  const change = useChangeSettings()

  if (!info) return null

  const last = info.last_status
  const checked = checkedAt ? `, checked at ${timeOf(checkedAt)}` : ""
  const latest = info.latest_version
    ? `Latest is ${named(info.latest_version)}${checked}.`
    : checkedAt
      ? "Couldn't find the latest release."
      : ""
  const busy = restarting || last?.status === "updating"
  const status = busy
    ? "Updating… Arza restarts when it's done."
    : info.check_error
      ? `Couldn't check for updates: ${info.check_error}`
      : info.update_available
        ? info.managed
          ? `${info.latest_version} is out.`
          : `${info.latest_version} is out. ${cantUpdate}`
        : info.latest_version && bare(info.latest_version) === bare(info.current_version)
          ? `Up to date. ${latest}`
          : latest
  const history =
    busy || !last
      ? ""
      : last.status === "error"
        ? `The last update didn't finish: ${last.error || "it failed"}.`
        : last.status === "updated" && bare(last.version) === bare(info.current_version)
          ? `Updated ${momentInWords(last.at)}.`
          : ""
  const notes = info.update_available && !busy ? info.release_url : undefined
  const text = [status, history].filter(Boolean).join(" ")

  return (
    <Part id="server">
      <Row
        id="updates"
        label={`Version ${named(info.current_version)}`}
        detail={
          (text || notes) && (
            <>
              {text}
              {notes && (
                <>
                  {text && " "}
                  <a href={notes} target="_blank" rel="noreferrer" className="text-foreground underline underline-offset-2">
                    What's new
                  </a>
                </>
              )}
            </>
          )
        }
        action={
          info.update_available && info.managed ? (
            <Button size="sm" disabled={busy || update.isPending} onClick={() => update.mutate()}>
              Update to {info.latest_version}
            </Button>
          ) : (
            <Button size="sm" variant="outline" disabled={check.isPending || busy} onClick={() => check.mutate()}>
              {check.isPending ? "Checking…" : "Check for updates"}
            </Button>
          )
        }
      />
      {info.managed && (
        <Row
          id="ai-updates"
          detail="An app connected to Arza may install a new release and restart the server. Only you can change this."
          action={
            <Switch
              aria-label="AI clients can install updates"
              checked={settings?.allow_ai_updates === true}
              disabled={!settings || change.isPending}
              onCheckedChange={(on) => change.mutate({ allow_ai_updates: on })}
            />
          }
        />
      )}
      {settings && (
        <Row
          id="storage"
          detail={
            settings.storage_mode === "s3"
              ? "In an S3 bucket, set in the server's configuration."
              : "On the server's own disk, next to its database."
          }
        />
      )}
    </Part>
  )
}
