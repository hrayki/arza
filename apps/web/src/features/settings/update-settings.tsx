import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { formatDistanceToNow } from "date-fns"
import { useState } from "react"
import { toast } from "sonner"
import { api, unwrap } from "@/api/client"
import { Button } from "@/components/ui/button"
import { Line, Section } from "./account-settings"

const updateKey = ["system-update"] as const

const bare = (v?: string) => (v ?? "").trim().replace(/^v/, "")

const named = (v: string) => (/^\d/.test(v.trim()) ? `v${v.trim()}` : v.trim())

async function backAfterRestart(from: string) {
  const deadline = Date.now() + 180_000
  let away = false
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 2000))
    try {
      const res = await fetch("/api/v1/system/update", { cache: "no-store" })
      if (!res.ok) {
        away = true
        continue
      }
      const info = (await res.json()) as { current_version?: string }
      if (away || info.current_version !== from) return true
    } catch {
      away = true
    }
  }
  return false
}

export function UpdateSettings() {
  const qc = useQueryClient()
  const { data: info } = useQuery({ queryKey: updateKey, queryFn: () => unwrap(api.GET("/api/v1/system/update")) })
  const [restarting, setRestarting] = useState(false)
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
      setRestarting(true)
      if (await backAfterRestart(info?.current_version ?? "")) {
        window.location.reload()
        return
      }
      setRestarting(false)
      qc.invalidateQueries({ queryKey: updateKey })
      toast.error("Arza hasn't come back yet. Reload the page in a minute.")
    },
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
          : `${info.latest_version} is out. This server can't update itself: update it where you installed Arza.`
        : info.latest_version && bare(info.latest_version) === bare(info.current_version)
          ? `Up to date. ${latest}`
          : latest
  const history =
    busy || !last
      ? ""
      : last.status === "error"
        ? `The last update didn't finish: ${last.error || "it failed"}.`
        : last.status === "updated" && bare(last.version) === bare(info.current_version)
          ? `Updated ${formatDistanceToNow(new Date(last.at), { addSuffix: true })}.`
          : ""
  const notes = info.update_available && !busy ? info.release_url : undefined
  const text = [status, history].filter(Boolean).join(" ")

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
      </Section>
    </div>
  )
}
