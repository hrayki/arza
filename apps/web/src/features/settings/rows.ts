import type { LucideIcon } from "lucide-react"
import { CircleUserRound, HardDriveDownload, Server, SunMoon, Waypoints } from "lucide-react"

export const settingParts = [
  { id: "you", title: "You", icon: CircleUserRound },
  { id: "look", title: "Look and time", icon: SunMoon },
  { id: "ai", title: "Your AI", icon: Waypoints },
  { id: "copies", title: "Import and export", icon: HardDriveDownload },
  { id: "server", title: "This server", icon: Server },
] as const satisfies { id: string; title: string; icon: LucideIcon }[]

export type SettingPart = (typeof settingParts)[number]["id"]

export const settingRows = [
  { id: "username", part: "you", label: "Username", words: "account name sign out log out" },
  { id: "password", part: "you", label: "Change password", words: "account" },
  { id: "two-factor", part: "you", label: "Two-factor sign-in", words: "2fa totp authenticator code recovery security" },
  { id: "devices", part: "you", label: "Where you're signed in", words: "sessions devices browsers phones sign out everywhere" },
  { id: "theme", part: "look", label: "Theme", words: "light dark colour appearance mode" },
  { id: "time-zone", part: "look", label: "Time zone", words: "clock reminders" },
  { id: "keyboard", part: "look", label: "Keyboard shortcuts", words: "keys" },
  { id: "connect", part: "ai", label: "Connect an AI app", words: "mcp claude chatgpt codex cursor address" },
  { id: "tokens", part: "ai", label: "Tokens", words: "mcp api key script new revoke" },
  { id: "backup", part: "copies", label: "Download a backup", words: "export zip save" },
  { id: "readable", part: "copies", label: "Download a readable copy", words: "export zip markdown ics" },
  { id: "import", part: "copies", label: "Import a backup", words: "restore upload zip move" },
  { id: "updates", part: "server", label: "Updates", words: "version release new" },
  { id: "ai-updates", part: "server", label: "AI clients can install updates", words: "version release permission" },
  { id: "storage", part: "server", label: "Where files are kept", words: "disk bucket s3 storage" },
] as const satisfies { id: string; part: SettingPart; label: string; words: string }[]

export type SettingId = (typeof settingRows)[number]["id"]

export const isSetting = (id: unknown): id is SettingId => settingRows.some((row) => row.id === id)

export function settingsFor(asked: string) {
  const words = asked.trim().toLowerCase().split(/\s+/)
  return settingRows.filter((row) => {
    const title = settingParts.find((part) => part.id === row.part)?.title
    const text = `${row.label} ${row.words} ${title}`.toLowerCase()
    return words.every((word) => text.includes(word))
  })
}
