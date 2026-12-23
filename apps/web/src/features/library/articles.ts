import type { ArticleEntity } from "@/api/schema"
import { plural } from "@/lib/utils"

const { floor, max, round } = Math

export const minutesOf = (a: ArticleEntity) => a.metadata.reading_minutes ?? 0

export const isOver = ({ properties: { status } }: ArticleEntity) => status === "done" || status === "dropped"

export const isBegun = ({ properties: { status } }: ArticleEntity) => status === "in_progress"

export function minutesLeft(a: ArticleEntity) {
  const all = minutesOf(a)
  return all && max(1, round((all * (100 - (a.properties.read_to ?? 0))) / 100))
}

export function sayLength(a: ArticleEntity) {
  const minutes = minutesOf(a)
  if (!minutes) return ""
  if (!isBegun(a) || !a.properties.read_to) return `${minutes} min`
  return a.properties.read_to >= 100 ? "Read to the end" : `${minutesLeft(a)} min left`
}

export const minutesIn = (articles: ArticleEntity[]) => articles.reduce((n, a) => n + minutesOf(a), 0)

export function sayTime(minutes: number) {
  if (!minutes) return undefined
  if (minutes < 60) return `${minutes} min`
  const [hours, rest] = [floor(minutes / 60), minutes % 60]
  return rest && hours < 10 ? `${plural(hours, "hour")} ${rest} min` : plural(round(minutes / 60), "hour")
}

export type Length = "any" | "short" | "middling" | "long"

const lengths: Record<Exclude<Length, "any">, (minutes: number) => boolean> = {
  short: (m) => m > 0 && m <= 5,
  middling: (m) => m > 5 && m <= 15,
  long: (m) => m > 15,
}

export const isLength = (a: ArticleEntity, length: Length) => length === "any" || lengths[length](minutesLeft(a))
