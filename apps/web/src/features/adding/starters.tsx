import { createContext, lazy, Suspense, use, useMemo, useRef, useState, type ReactNode } from "react"
import type { TitleKind } from "@/api/schema"
import type { EventTarget } from "@/features/calendar/event-dialog"
import { pickedFromInput } from "@/features/files/api"
import { useUpload } from "@/features/files/uploads"
import { useAdding } from "./adding"

const EventDialog = lazy(() => import("@/features/calendar/event-dialog").then((m) => ({ default: m.EventDialog })))
const AddTitleDialog = lazy(() => import("@/features/library/add-title-dialog").then((m) => ({ default: m.AddTitleDialog })))

export type Starters = {
  event: (target: EventTarget) => void
  pickFiles: () => void
  upload: (files: FileList) => void
  lookUp: (kind: TitleKind, words: string) => void
}

const Context = createContext<Starters | null>(null)

export function useStarters(): Starters {
  const starters = use(Context)
  if (!starters) throw new Error("useStarters needs StartersProvider above it")
  return starters
}

export function StartersProvider({ children }: { children: ReactNode }) {
  const [lookUp, setLookUp] = useState<{ kind: TitleKind; words: string } | null>(null)
  const [event, setEvent] = useState<EventTarget | null>(null)
  const files = useRef<HTMLInputElement>(null)
  const send = useUpload()
  const { confirm } = useAdding()
  const starters = useMemo<Starters>(
    () => ({
      event: setEvent,
      pickFiles: () => files.current?.click(),
      upload: (picked) => send(pickedFromInput(picked)),
      lookUp: (kind, words) => setLookUp({ kind, words }),
    }),
    [send],
  )
  return (
    <Context value={starters}>
      {children}
      <input
        ref={files}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          if (e.target.files?.length) starters.upload(e.target.files)
          e.target.value = ""
        }}
      />
      <Suspense>
        {lookUp && <AddTitleDialog kind={lookUp.kind} words={lookUp.words} onClose={() => setLookUp(null)} />}
        {event && <EventDialog target={event} onClose={() => setEvent(null)} onAdded={confirm} />}
      </Suspense>
    </Context>
  )
}
