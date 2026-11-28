import { Link, useParams } from "@tanstack/react-router"
import { ChefHat, ChevronLeft, ChevronRight, Timer, X } from "lucide-react"
import { useCallback, useEffect, useMemo, useState } from "react"
import { toast } from "sonner"
import { useEntity } from "@/api/hooks"
import { Button } from "@/components/ui/button"
import { LogRecipeDialog } from "@/features/health/recipe-food"
import { cn } from "@/lib/utils"

const listMarker = /^\s*(?:[-*+•]|\d+[.)])\s+/

// The list under one of a recipe's headings ("## Ingredients", "## Steps"…); steps written as paragraphs count too.
function section(body: string, names: string[]) {
  const lines = body.split("\n")
  const start = lines.findIndex((l) => {
    const m = /^#{1,4}\s*(.+?)\s*:?\s*$/.exec(l.trim())
    return m && names.some((n) => m[1].toLowerCase().startsWith(n))
  })
  if (start < 0) return []
  const out: string[] = []
  for (const l of lines.slice(start + 1)) {
    const t = l.trim()
    if (/^#{1,4}\s/.test(t)) break
    if (t) out.push(t.replace(listMarker, "").replace(/\*\*(.+?)\*\*/g, "$1"))
  }
  return out
}

// "simmer for 10–15 minutes" → 15 minutes, in seconds.
function durations(step: string) {
  const out: { label: string; seconds: number }[] = []
  const re = /(\d+(?:[.,]\d+)?)(?:\s*(?:-|–|to)\s*(\d+(?:[.,]\d+)?))?\s*(hours?|hrs?|h\b|minutes?|mins?|m\b|seconds?|secs?|s\b)/gi
  for (const m of step.matchAll(re)) {
    const n = parseFloat((m[2] ?? m[1]).replace(",", "."))
    const u = m[3].toLowerCase()
    const seconds = Math.round(n * (u.startsWith("h") ? 3600 : u.startsWith("s") ? 1 : 60))
    if (seconds > 0 && seconds <= 24 * 3600 && !out.some((o) => o.seconds === seconds)) out.push({ label: m[0], seconds })
  }
  return out
}

const clock = (s: number) => {
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = s % 60
  return h ? `${h}:${String(m).padStart(2, "0")}:${String(sec).padStart(2, "0")}` : `${m}:${String(sec).padStart(2, "0")}`
}

const span = (s: number) =>
  [
    Math.floor(s / 3600) && `${Math.floor(s / 3600)} h`,
    Math.floor((s % 3600) / 60) && `${Math.floor((s % 3600) / 60)} min`,
    s % 60 && `${s % 60} s`,
  ]
    .filter(Boolean)
    .join(" ")

function beep() {
  try {
    const ctx = new AudioContext()
    for (let i = 0; i < 3; i++) {
      const o = ctx.createOscillator()
      const g = ctx.createGain()
      o.frequency.value = 880
      g.gain.setValueAtTime(0.25, ctx.currentTime + i * 0.35)
      g.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + i * 0.35 + 0.3)
      o.connect(g).connect(ctx.destination)
      o.start(ctx.currentTime + i * 0.35)
      o.stop(ctx.currentTime + i * 0.35 + 0.3)
    }
  } catch {
    // no sound to play here
  }
}

type RunningTimer = { id: number; label: string; ends: number }

/** Cooking a recipe: one step at a time in large type, the ingredients to tick off, and timers from the steps. */
export function CookPage() {
  const { id } = useParams({ from: "/app/food/cook/$id" })
  const { data: e } = useEntity(id)
  const body = e?.body ?? ""
  const ingredients = useMemo(() => section(body, ["ingredient"]), [body])
  const steps = useMemo(() => section(body, ["step", "method", "instruction", "direction", "preparation"]), [body])
  const [at, setAt] = useState(0)
  const [got, setGot] = useState<Set<number>>(new Set())
  const [timers, setTimers] = useState<RunningTimer[]>([])
  const [now, setNow] = useState(() => Date.now())
  const [made, setMade] = useState(false)
  const last = steps.length - 1

  useEffect(() => {
    let lock: WakeLockSentinel | null = null
    const take = () =>
      navigator.wakeLock
        ?.request("screen")
        .then((l) => (lock = l))
        .catch(() => {})
    void take()
    const again = () => document.visibilityState === "visible" && void take()
    document.addEventListener("visibilitychange", again)
    return () => {
      document.removeEventListener("visibilitychange", again)
      void lock?.release()
    }
  }, [])

  useEffect(() => {
    if (!timers.length) return
    const t = setInterval(() => {
      const n = Date.now()
      setNow(n)
      setTimers((list) => {
        const done = list.filter((x) => x.ends <= n)
        for (const d of done) {
          beep()
          toast(`Time's up: ${d.label}`, { duration: 15000 })
        }
        return done.length ? list.filter((x) => x.ends > n) : list
      })
    }, 500)
    return () => clearInterval(t)
  }, [timers.length])

  const go = useCallback((d: number) => setAt((i) => Math.min(Math.max(0, i + d), Math.max(0, last))), [last])
  useEffect(() => {
    const key = (ev: KeyboardEvent) => {
      if ((ev.target as HTMLElement).closest("input, textarea, [contenteditable]")) return
      if (ev.key === "ArrowRight" || ev.key === " ") {
        ev.preventDefault()
        go(1)
      }
      if (ev.key === "ArrowLeft") go(-1)
    }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  }, [go])

  if (!e) return null
  const step = steps[at] ?? ""
  const start = (label: string, seconds: number) => {
    setNow(Date.now())
    setTimers((t) => [...t, { id: Date.now(), label, ends: Date.now() + seconds * 1000 }])
  }

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2 border-b px-3">
        <Link
          to="/food"
          search={{ recipe: e.id }}
          className="flex items-center gap-1 rounded-md px-1.5 py-1 text-sm text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <ChevronLeft className="size-4" /> Recipe
        </Link>
        <span className="min-w-0 flex-1 truncate text-sm font-medium">{e.title}</span>
        {timers.map((t) => (
          <span key={t.id} className="flex items-center gap-1.5 rounded-full bg-accent px-2.5 py-1 text-sm tabular-nums">
            <Timer className="size-3.5" />
            {clock(Math.max(0, Math.ceil((t.ends - now) / 1000)))}
            <button
              onClick={() => setTimers((l) => l.filter((x) => x.id !== t.id))}
              aria-label={`Stop the ${t.label} timer`}
              className="text-muted-foreground hover:text-foreground"
            >
              <X className="size-3.5" />
            </button>
          </span>
        ))}
      </div>
      <div className="flex min-h-0 flex-1 max-md:flex-col">
        {ingredients.length > 0 && (
          <aside className="w-80 shrink-0 overflow-y-auto border-r p-4 max-md:max-h-48 max-md:w-full max-md:border-r-0 max-md:border-b">
            <h2 className="mb-2 text-xs font-semibold tracking-wide text-muted-foreground uppercase">Ingredients</h2>
            <ul className="space-y-1">
              {ingredients.map((x, i) => (
                <li key={i}>
                  <button
                    onClick={() =>
                      setGot((s) => {
                        const n = new Set(s)
                        if (n.has(i)) n.delete(i)
                        else n.add(i)
                        return n
                      })
                    }
                    className={cn(
                      "w-full rounded-md px-2 py-1 text-left text-sm hover:bg-accent/60",
                      got.has(i) && "text-muted-foreground line-through",
                    )}
                  >
                    {x}
                  </button>
                </li>
              ))}
            </ul>
          </aside>
        )}
        <main className="flex min-h-0 flex-1 flex-col">
          {steps.length === 0 ? (
            <div className="m-auto max-w-sm p-6 text-center text-sm text-muted-foreground">
              <ChefHat className="mx-auto mb-2 size-6 opacity-50" />
              This recipe has no steps yet. Write them under a “## Steps” heading in its notes, one to a line.
            </div>
          ) : (
            <>
              <div className="flex min-h-0 flex-1 flex-col justify-center overflow-y-auto px-6 py-8 md:px-16">
                <div className="mb-4 text-sm text-muted-foreground">
                  Step {at + 1} of {steps.length}
                </div>
                <p className="font-reading max-w-3xl text-2xl leading-relaxed md:text-[32px]">{step}</p>
                <div className="mt-6 flex flex-wrap gap-2">
                  {durations(step).map((d) => (
                    <Button key={d.label} variant="outline" onClick={() => start(d.label, d.seconds)}>
                      <Timer className="size-4" /> Start a {span(d.seconds)} timer
                    </Button>
                  ))}
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-2 border-t p-3">
                <Button variant="outline" size="lg" disabled={at === 0} onClick={() => go(-1)}>
                  <ChevronLeft className="size-4" /> Back
                </Button>
                <div className="flex flex-1 justify-center gap-1">
                  {steps.map((_, i) => (
                    <button
                      key={i}
                      onClick={() => setAt(i)}
                      aria-label={`Step ${i + 1}`}
                      className={cn("size-2 rounded-full", i === at ? "bg-foreground" : "bg-muted-foreground/30")}
                    />
                  ))}
                </div>
                {at < last ? (
                  <Button size="lg" onClick={() => go(1)}>
                    Next <ChevronRight className="size-4" />
                  </Button>
                ) : (
                  <Button size="lg" onClick={() => setMade(true)}>
                    <ChefHat className="size-4" /> Made it
                  </Button>
                )}
              </div>
            </>
          )}
        </main>
      </div>
      <LogRecipeDialog e={e} cooked open={made} onOpenChange={setMade} />
    </div>
  )
}
