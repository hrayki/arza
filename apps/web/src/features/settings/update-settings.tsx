import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Button } from "@/components/ui/button"
import { Switch } from "@/components/ui/switch"
import {
  backAfterRestart,
  bare,
  cantUpdate,
  named,
  setUpdateRestarting,
  updateKey,
  useUpdateInfo,
  useUpdateRestarting,
} from "@/components/update-button"
import { Line, Section } from "./account-settings"

const settingsKey = ["settings"] as const

export function UpdateSettings() {
  const qc = useQueryClient()
  const { data: info } = useUpdateInfo()
  const restarting = useUpdateRestarting()
  const [checkedAt, setCheckedAt] = useState<Date | null>(null)
  const check = useMutation({
    mutationFn: () => unwrap(api.GET("/api/v1/system/update", { params: { query: { refresh: true } } })),
    onSuccess: (res) => {
      qc.setQueryData(updateKey, res)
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
      qc.invalidateQueries({ queryKey: updateKey })
      toast.error("Arza hasn't come back yet. Reload the page in a minute.")
    },
  })
  const { data: settings } = useQuery({ queryKey: settingsKey, queryFn: () => unwrap(api.GET("/api/v1/settings")) })
  const allowAI = useMutation({
    mutationFn: (on: boolean) => unwrap(api.PATCH("/api/v1/settings", { body: { key: "allow_ai_updates", value: on } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: settingsKey }),
    onError: (err) => toast.error(err instanceof Error ? err.message : "Couldn't change that"),
  })
  if (!info) return null

  const last = info.last_status
  const checked = checkedAt
    ? `, checked ${Date.now() - checkedAt.getTime() < 60_000 ? "just now" : formatDistanceToNow(checkedAt, { addSuffix: true })}`
    : ""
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
          : `${info.latest_version} is out. ${cantUpdate(info)}`
        : info.latest_version && bare(info.latest_version) === bare(info.current_version)
          ? `Up to date. ${latest}`
          : latest
  const old =
    info.launcher_old && !info.update_available && !busy
      ? "This server's container image is too old to install the next update itself: pull the current image."
      : ""
  const history =
    busy || !last
      ? ""
      : last.status === "error"
        ? `The last update didn't finish: ${last.error || "it failed"}.`
        : last.status === "updated" && bare(last.version) === bare(info.current_version)
          ? `Updated ${formatDistanceToNow(new Date(last.at), { addSuffix: true })}.`
          : ""
  const notes = info.update_available && !busy ? info.release_url : undefined
  const text = [status, history, old].filter(Boolean).join(" ")

  return (
    <div className="space-y-8">
      <Section title="Arza">
        <Line
          first
          label={`Version ${named(info.current_version)}`}
          detail={
            (text || notes) && (
              <>
                {text}
                {notes && (
                  <>
                    {text && " "}
                    <a href={notes} target="_blank" rel="noreferrer" className="underline underline-offset-2 hover:text-foreground">
                      What's new
                    </a>
                  </>
                )}
              </>
            )
          }
          action={
            info.update_available && info.managed ? (
              <Button disabled={busy || update.isPending} onClick={() => update.mutate()}>
                Update to {info.latest_version}
              </Button>
            ) : (
              <Button variant="outline" disabled={check.isPending || busy} onClick={() => check.mutate()}>
                {check.isPending ? "Checking…" : "Check for updates"}
              </Button>
            )
          }
        />
        {info.managed && (
          <Line
            label="AI clients can install updates"
            detail="Let an AI client connected to Arza install a new release and restart the server. Only you can change this."
            action={
              <Switch
                aria-label="AI clients can install updates"
                checked={settings?.allow_ai_updates === true}
                disabled={!settings || allowAI.isPending}
                onCheckedChange={(on) => allowAI.mutate(on)}
              />
            }
          />
        )}
      </Section>
    </div>
  )
}
