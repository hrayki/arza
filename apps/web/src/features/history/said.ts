import type { Activity, ChangedPart } from "@/api/schema"
import { formatSize } from "@/features/files/api"
import { KINDS, type MediaKind } from "@/features/library/kinds"
import { fullDay, timeOf } from "@/lib/dates"
import { plural } from "@/lib/utils"

const isMedia = (type?: string): type is MediaKind => !!type && type in KINDS

const day = (value: string) => fullDay(value.slice(0, 10))

const hasTime = (value: string) => value.includes("T")

const when = (value: string) => (hasTime(value) ? `${fullDay(value)}, ${timeOf(value)}` : day(value))

const named: Partial<Record<string, string>> = {
  location: "Place",
  current_page: "Page",
  platform: "Platform",
  priority: "Priority",
  due_time: "Time",
  track_number: "Track number",
  disc_number: "Disc",
  theme: "Theme",
  time_zone: "Time zone",
  allow_ai_updates: "Updates by an AI",
  edition_id: "Edition",
}

const repeats: Partial<Record<string, string>> = { daily: "every day", weekly: "every week", monthly: "every month", yearly: "every year" }

const upper = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

const plain = (what: string) => named[what] ?? upper(what.replaceAll("_", " "))

const switched = (value: string) => (value === "true" ? "on" : value === "false" || !value ? "off" : value)

function sayChange({ what, from = "", to = "" }: ChangedPart, type?: string): string | undefined {
  switch (what) {
    case "title":
      return from ? `Renamed from “${from}”` : undefined
    case "words": {
      const more = Number(to) - Number(from)
      return more > 0 ? `Wrote ${plural(more, "word")}` : more < 0 ? `Took out ${plural(-more, "word")}` : "Changed the words"
    }
    case "folder":
      return to ? `Moved to ${to}` : from ? `Moved out of ${from}` : "Moved"
    case "locked":
      return to === "true" ? "Hidden from AI" : "Shown to AI"
    case "pinned":
      return to === "true" ? "Pinned" : "Unpinned"
    case "favourite":
      return to === "true" ? "Made a favourite" : "No longer a favourite"
    case "done":
      return to === "true" ? "Marked done" : "Marked not done"
    case "status": {
      const label = isMedia(type) ? KINDS[type].statuses.find((s) => s.id === to)?.label : undefined
      return label ? `Marked “${label}”` : "Status cleared"
    }
    case "due_date":
      return !to ? "Date taken away" : from ? `Moved to ${day(to)}` : `Planned for ${day(to)}`
    case "start":
    case "start_date":
      return to ? `Moved to ${when(to)}` : undefined
    case "end":
    case "end_date":
      return to ? `Ends ${when(to)}` : undefined
    case "finished_on":
      return to ? `Finished on ${day(to)}` : undefined
    case "all_day":
      return to === "true" ? "Made an all-day event" : "Given a time"
    case "repeat":
      return repeats[to] ? `Repeats ${repeats[to]}` : "Stopped repeating"
    case "repeat_until":
      return to ? `Repeats until ${day(to)}` : "Repeats without an end"
    case "remind_minutes_before":
      return !to ? "Reminder taken away" : from ? "Reminder changed" : "Reminder added"
    case "current_page":
      return !to ? undefined : from ? `Page ${from} → ${to}` : `On page ${to}`
    case "read_to":
      return !to ? undefined : Number(to) >= 100 ? "Read to the end" : `Read to ${to}%`
    case "turned":
      return `Turned ${Math.abs(Number(to))}° ${Number(to) < 0 ? "left" : "right"}`
    case "content":
      return `New version, ${formatSize(Number(from))} → ${formatSize(Number(to))}`
    case "tracks":
      return "Changed its songs"
    case "titles":
      return "Changed its titles or their order"
    case "details":
      return "Changed its details"
    case "restored":
      return "Taken back out of the trash"
    case "time_zone":
      return type === "settings" ? `${plain(what)}: ${from || "none"} → ${to || "none"}` : undefined
    case "edition_id":
      return "Another edition"
    case "allow_ai_updates":
      return `${plain(what)}: ${switched(to)}`
    case "repeat_every":
      return `Repeats every ${to || 1}`
    default:
      return from && to ? `${plain(what)}: ${from} → ${to}` : to ? `${plain(what)}: ${to}` : `${plain(what)} taken away`
  }
}

function sayEdit(changed: ChangedPart[], type?: string) {
  const starts = changed.some((c) => c.what === "start" || c.what === "start_date")
  const said = changed.filter((c) => !(starts && (c.what === "end" || c.what === "end_date"))).map((c) => sayChange(c, type))
  return [...new Set(said.filter((line) => line !== undefined))].join(" · ")
}

export function sayActivity({ action, changes, changed = [] }: Activity): string {
  const { type, relation, label, target_title: target, link, from, to, undo } = changes
  const other = target || "something"
  switch (action) {
    case "created":
      return type === "file" ? "Uploaded" : "Added"
    case "deleted":
      return "Deleted"
    case "linked":
      if (relation === "in_playlist") return `Put on ${other}`
      if (relation === "in_series") return `Added to ${other}`
      return `Linked to ${other}${label ? `, ${label}` : ""}`
    case "unlinked":
      if (relation === "in_playlist") return `Taken off ${other}`
      if (relation === "in_series") return `Taken out of ${other}`
      return `No longer linked to ${other}`
    case "fetched":
      return "Read this page"
    case "shared":
      return link === "upload" ? "Made a link to upload a file" : "Made a link to download this"
    case "requested":
      return "Asked for a file"
    case "downloaded":
      return "Downloaded"
    case "started":
      return `Started updating${from && to ? ` ${from} → ${to}` : ""}`
    case "updated": {
      const said = sayEdit(changed, type) || (changed.some((c) => c.what === "title") ? "Named" : "Changed")
      return undo ? `${said} (an undo)` : said
    }
  }
}
