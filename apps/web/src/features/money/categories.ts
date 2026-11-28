import {
  ArrowLeftRight,
  Banknote,
  Bus,
  Coins,
  Gift,
  GraduationCap,
  HeartPulse,
  House,
  Plane,
  Receipt,
  Repeat,
  ShoppingBag,
  ShoppingBasket,
  Tag,
  Ticket,
  Utensils,
  type LucideIcon,
} from "lucide-react"

export type Look = { icon: LucideIcon; color: string }

const known: Record<string, Look> = {
  groceries: { icon: ShoppingBasket, color: "var(--chart-2)" },
  "eating out": { icon: Utensils, color: "var(--chart-4)" },
  housing: { icon: House, color: "var(--chart-1)" },
  bills: { icon: Receipt, color: "var(--chart-3)" },
  transport: { icon: Bus, color: "var(--chart-1)" },
  shopping: { icon: ShoppingBag, color: "var(--chart-5)" },
  health: { icon: HeartPulse, color: "var(--chart-5)" },
  fun: { icon: Ticket, color: "var(--chart-3)" },
  subscriptions: { icon: Repeat, color: "var(--chart-4)" },
  travel: { icon: Plane, color: "var(--chart-1)" },
  education: { icon: GraduationCap, color: "var(--chart-2)" },
  gifts: { icon: Gift, color: "var(--chart-5)" },
  salary: { icon: Banknote, color: "var(--chart-2)" },
  "other income": { icon: Coins, color: "var(--chart-2)" },
}
const palette = ["var(--chart-1)", "var(--chart-4)", "var(--chart-2)", "var(--chart-3)", "var(--chart-5)"]

/** The icon and colour a category always wears, in its row, its bar and its chart. Ones Arza doesn't know get a tag
 * and a colour picked from the name, so they stay the same from month to month. */
export function look(category?: string, kind?: string): Look {
  if (kind === "transfer") return { icon: ArrowLeftRight, color: "var(--muted-foreground)" }
  const name = (category ?? "").trim().toLowerCase()
  if (!name || name === "other") return { icon: Tag, color: "var(--muted-foreground)" }
  if (known[name]) return known[name]
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return { icon: Tag, color: palette[h % palette.length] }
}
