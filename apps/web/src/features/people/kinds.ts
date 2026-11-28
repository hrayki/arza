import { ChefHat, type LucideIcon } from "lucide-react"

export type CollectionKind = "recipe"

type Option = { id: string; label: string }

export type FieldSpec =
  | { key: string; label: string; kind: "text"; placeholder?: string; href?: (v: string) => string }
  | { key: string; label: string; kind: "enum"; options: Option[] }
  | { key: string; label: string; kind: "minutes" | "count" }
  | { key: string; label: string; kind: "date" }

export type CollectionInfo = {
  label: string
  plural: string
  noun: string
  path: "/health"
  icon: LucideIcon
  newPlaceholder: string
  fields: FieldSpec[]
  layout: "cards"
  bodyLabel: string
  subtitle: (p: Record<string, unknown>, refTitle: (id: string) => string | undefined) => string
}

const web = (v: string) => (/^https?:\/\//i.test(v) ? v : `https://${v}`)
const str = (v: unknown) => (typeof v === "string" ? v : "")

const recipeStatuses: Option[] = [
  { id: "want_to_try", label: "Want to try" },
  { id: "made", label: "Made it" },
]

export function formatMinutes(m: unknown) {
  if (typeof m !== "number" || m <= 0) return ""
  const h = Math.floor(m / 60)
  return [h ? `${h} h` : "", m % 60 ? `${m % 60} min` : ""].filter(Boolean).join(" ")
}

export const COLLECTIONS: Record<CollectionKind, CollectionInfo> = {
  recipe: {
    label: "Recipe",
    plural: "Recipes",
    noun: "recipe",
    path: "/health",
    icon: ChefHat,
    newPlaceholder: "Name of the dish",
    layout: "cards",
    bodyLabel: "Recipe",
    fields: [
      { key: "status", label: "Status", kind: "enum", options: recipeStatuses },
      { key: "prep_minutes", label: "Prep", kind: "minutes" },
      { key: "cook_minutes", label: "Cook", kind: "minutes" },
      { key: "total_minutes", label: "Total", kind: "minutes" },
      { key: "cuisine", label: "Cuisine", kind: "text" },
      { key: "course", label: "Course", kind: "text" },
      { key: "source_url", label: "Source", kind: "text", href: web },
      { key: "image", label: "Photo", kind: "text", placeholder: "Link to a photo", href: web },
      { key: "times_made", label: "Times made", kind: "count" },
      { key: "last_made", label: "Last made", kind: "date" },
    ],
    subtitle: (p) => [formatMinutes(p.total_minutes), str(p.cuisine), str(p.course)].filter(Boolean).join(" · "),
  },
}

export const isCollection = (t: string): t is CollectionKind => t in COLLECTIONS
