import { useCallback, useLayoutEffect, type ReactNode } from "react"
import { toast } from "sonner"
import type { Entity } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { create, useEdits, useUnsaved } from "@/lib/editing"
import type { Edits } from "@/lib/edits"
import { useOpenEntity } from "@/lib/open-entity"
import { lookOf } from "@/lib/type-icon"
import { cn } from "@/lib/utils"

export function SaveIndicator({ edits, quiet }: { edits: Edits; quiet?: boolean }) {
  const { is } = edits.state
  if (quiet && is === "saved") return null
  const label = { saved: "Saved", editing: "Editing…", saving: "Saving…", failed: "Not saved", conflict: "Not saved", gone: "Not saved" }[
    is
  ]
  const wrong = is === "failed" || is === "conflict" || is === "gone"
  return (
    <span role="status" className={cn("text-xs text-muted-foreground", wrong && "text-destructive")}>
      {label}
    </span>
  )
}

function Notice({ className, actions, children }: { className?: string; actions: ReactNode; children: ReactNode }) {
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl border border-ochre/40 bg-ochre-soft px-4 py-2.5 text-sm",
        className,
      )}
    >
      <span className="min-w-48 flex-1">{children}</span>
      <span className="flex shrink-0 flex-wrap gap-2">{actions}</span>
    </div>
  )
}

const thing = (edits: Edits) => (edits.kind ? lookOf(edits.kind).name.toLowerCase() : "item")
const named = (edits: Edits) => (edits.label ? `“${edits.label}”` : `An untitled ${thing(edits)}`)
const keepsFailing = (edits: Edits) => edits.state.is === "failed" && (edits.isNew || edits.state.tries > 1 || !edits.state.again)

function useKeepAsNote() {
  const openEntity = useOpenEntity()
  return async (edits: Edits) => {
    const making = create({ type: "note", title: edits.text("title") || edits.label, body: edits.text("body") })
    edits.drop()
    const note = await making
    if (note) await openEntity(note)
  }
}

function useTheirs(edits: Edits) {
  return () => {
    const dropped = edits.useTheirs()
    toast("Your last words were dropped", { action: { label: "Undo", onClick: () => edits.rewrite(dropped) } })
  }
}

export function SaveNotice({ edits, className }: { edits: Edits; className?: string }) {
  const keepAsNote = useKeepAsNote()
  const theirs = useTheirs(edits)
  const { state } = edits
  if (state.is === "conflict")
    return (
      <Notice
        className={className}
        actions={
          <>
            <Button size="sm" variant="outline" onClick={theirs}>
              Use their version
            </Button>
            <Button size="sm" onClick={() => void edits.keepMine()}>
              Keep mine
            </Button>
          </>
        }
      >
        This {thing(edits)} was changed somewhere else while you were editing.
      </Notice>
    )
  if (state.is === "gone")
    return (
      <Notice
        className={className}
        actions={
          <>
            <Button size="sm" variant="outline" onClick={() => edits.drop()}>
              Drop them
            </Button>
            {edits.text("body") && (
              <Button size="sm" onClick={() => void keepAsNote(edits)}>
                Keep as a new note
              </Button>
            )}
          </>
        }
      >
        This {thing(edits)} was deleted before your last words were saved.
      </Notice>
    )
  if (state.is === "failed" && keepsFailing(edits))
    return (
      <Notice
        className={className}
        actions={
          <Button size="sm" variant="outline" onClick={() => void edits.flush()}>
            Try now
          </Button>
        }
      >
        Not saved: {state.why}.{" "}
        {edits.onlyInMemory
          ? "This browser has no room to keep your words, so leave this page open."
          : state.again
            ? "Arza keeps trying, and your words are safe in this browser."
            : "Your words are safe in this browser."}
      </Notice>
    )
  return null
}

function UnsavedRow({ edits }: { edits: Edits }) {
  const openEntity = useOpenEntity()
  const keepAsNote = useKeepAsNote()
  const { state } = edits
  const says =
    state.is === "conflict"
      ? "was changed somewhere else, so your last words aren't saved."
      : state.is === "gone"
        ? "was deleted before your last words were saved."
        : `isn't saved yet: ${state.is === "failed" ? state.why : "it's being sent"}.`
  return (
    <Notice
      className="rounded-none border-x-0 border-b-0"
      actions={
        state.is === "gone" ? (
          <>
            <Button size="sm" variant="outline" onClick={() => edits.drop()}>
              Drop them
            </Button>
            {edits.text("body") && (
              <Button size="sm" onClick={() => void keepAsNote(edits)}>
                Keep as a new note
              </Button>
            )}
          </>
        ) : (
          <>
            {state.is === "failed" && (
              <Button size="sm" variant="outline" onClick={() => void edits.flush()}>
                Try now
              </Button>
            )}
            {edits.isNew ? (
              <Button size="sm" variant="outline" onClick={() => edits.drop()}>
                Drop it
              </Button>
            ) : (
              <Button size="sm" variant={state.is === "failed" ? "outline" : "default"} onClick={() => void openEntity(edits.id)}>
                Open
              </Button>
            )}
          </>
        )
      }
    >
      {named(edits)} {says}
    </Notice>
  )
}

export function UnsavedBar() {
  const rows = useUnsaved().filter((e) => e.watched === 0 && (e.state.is === "conflict" || e.state.is === "gone" || keepsFailing(e)))
  if (rows.length === 0) return null
  return (
    <div className="max-h-40 shrink-0 overflow-y-auto print:hidden">
      {rows.map((edits) => (
        <UnsavedRow key={edits.id} edits={edits} />
      ))}
    </div>
  )
}

export function TitleField({ item, required, className }: { item: Entity; required?: boolean; className?: string }) {
  const edits = useEdits(item)
  const title = edits.text("title")
  const neverEmpty = useCallback(() => {
    if (required && !edits.text("title").trim()) edits.takeBack("title")
  }, [edits, required])
  useLayoutEffect(() => neverEmpty, [neverEmpty])
  return (
    <div className="min-w-0 flex-1">
      <textarea
        rows={1}
        value={title}
        aria-label="Title"
        placeholder="Untitled"
        onChange={(e) => edits.edit({ title: e.target.value.replace(/\s*\n\s*/g, " ") }, { hold: true })}
        onBlur={() => {
          neverEmpty()
          void edits.flush()
        }}
        onKeyDown={(e) => {
          if (e.key !== "Enter" || e.nativeEvent.isComposing) return
          e.preventDefault()
          e.currentTarget.blur()
        }}
        className={cn(
          "field-sizing-content -mb-[0.15em] w-full resize-none bg-transparent pb-[0.15em] max-md:-mt-2.5 max-md:pt-2.5 outline-none placeholder:text-muted-foreground/80",
          className,
        )}
      />
      <SaveNotice edits={edits} className="mt-2" />
    </div>
  )
}
