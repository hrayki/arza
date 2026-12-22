import type { QueryClient } from "@tanstack/react-query"
import { format } from "date-fns"
import { toast } from "sonner"
import { askWhich } from "@/components/confirm"
import { Button } from "@/components/ui/button"
import { unfinishedEvents, type Unfinished } from "@/features/calendar/unfinished"
import { saveEverything, useUnsaved } from "@/lib/editing"
import type { Edits } from "@/lib/edits"
import { signOut } from "@/lib/session"

const patience = 4_000

type Words = { name: string; copy: string }

const named = (title: string) => (title.trim() ? `“${title.trim()}”` : "something untitled")
const joined = (parts: (string | false | undefined)[]) => parts.filter(Boolean).join("\n\n")

const wordsOf = (edits: Edits): Words => ({
  name: named(edits.label),
  copy: edits
    .everythingUnsaved()
    .map(({ title, body, properties }) => joined([`# ${title ?? edits.label}`, body, properties && JSON.stringify(properties, null, 2)]))
    .join("\n\n---\n\n"),
})

const eventWords = ({ form: { title, notes, ...rest } }: Unfinished): Words => ({
  name: named(title),
  copy: joined([`# ${title}`, notes, JSON.stringify(rest, null, 2)]),
})

function names(words: Words[]) {
  const shown = words.slice(0, 3).map(({ name }) => name)
  if (words.length > 3) shown.push(`${words.length - 3} more`)
  return new Intl.ListFormat("en").format(shown)
}

function download(words: Words[]) {
  const text = words.map(({ copy }) => copy).join("\n\n---\n\n")
  const link = document.createElement("a")
  link.href = URL.createObjectURL(new Blob([text], { type: "text/markdown" }))
  link.download = `arza-unsaved-${format(new Date(), "yyyy-MM-dd-HHmm")}.md`
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
}

export async function leave(qc: QueryClient) {
  const saving = toast.loading("Signing out…")
  const left = await saveEverything(patience)
  toast.dismiss(saving)
  const unsaved = [...left.map(wordsOf), ...Object.values(unfinishedEvents.get()).map(eventWords)]
  if (unsaved.length > 0) {
    const answer = await askWhich("Sign out with unsaved words?", {
      body: `Your last words in ${names(unsaved)} haven't reached the server. Signing out removes them from this browser.`,
      choices: [
        { label: "Sign out without them", value: "drop", destructive: true },
        { label: "Download them and sign out", value: "keep" },
      ],
    })
    if (!answer) return
    if (answer === "keep") download(unsaved)
  }
  try {
    await signOut(qc)
  } catch {
    toast.error("You're still signed in: the server can't be reached")
  }
}

export function WaitingWords() {
  const unsaved = [...useUnsaved().map(wordsOf), ...unfinishedEvents.held().map(eventWords)]
  if (unsaved.length === 0) return null
  return (
    <div role="alert" className="flex flex-col items-start gap-2 rounded-xl border border-ochre/40 bg-ochre-soft px-4 py-3 text-sm">
      <p>
        You were signed out before your last words in {names(unsaved)} were saved. Sign in to save them. Until then they're only in this
        open page.
      </p>
      <Button type="button" size="sm" variant="outline" onClick={() => download(unsaved)}>
        Download a copy
      </Button>
    </div>
  )
}
