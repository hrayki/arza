import { Link } from "@tanstack/react-router"
import { Folder, Lock, PenLine, Pin } from "lucide-react"
import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import { useNoteFolders } from "@/api/hooks"
import { keys } from "@/api/keys"
import type { FolderEntity, NoteCard } from "@/api/schema"
import { SectionTitle } from "@/components/page"
import { fitting, Rows, Tiles } from "@/components/virtual"
import { thumbUrl } from "@/features/files/api"
import { moment } from "@/lib/dates"
import { usePaged } from "@/lib/paged"
import { usePicture } from "@/lib/picture"
import { useIsMobile } from "@/lib/use-mobile"
import { cn } from "@/lib/utils"
import { useNewNote } from "./new-note"
import { dragged, WithNoteMenu } from "./note-menu"

const cardHeight = 212

export function useNoteCards(folder?: string) {
  return usePaged([...keys.noteCards(folder)], async (limit, offset) => {
    const { notes, total, pinned } = await unwrap(api.GET("/api/v1/notes", { params: { query: { folder_id: folder, limit, offset } } }))
    return { rows: notes, total, more: { pinned } }
  })
}

export function Blank({ folder, name }: { folder?: string; name?: string }) {
  const newNote = useNewNote()
  return (
    <button
      onClick={() => void newNote(folder)}
      className="group mb-8 flex h-14 w-full items-center gap-3 rounded-xl border bg-card px-4 text-left font-serif text-[20px] text-muted-foreground hover:border-input hover:text-foreground max-md:mb-5 max-md:text-[18px]"
    >
      <PenLine className="size-4.5 shrink-0" strokeWidth={1.7} />
      <span className="truncate leading-8">{name ? `Write in ${name}…` : "Write something…"}</span>
      <kbd className="ml-auto shrink-0 font-sans text-[12px] text-muted-foreground max-md:hidden">Alt N</kbd>
    </button>
  )
}

export function NoteCards({ folder, cards }: { folder?: string; cards: ReturnType<typeof useNoteCards> }) {
  const phone = useIsMobile()
  const { data: folders = [] } = useNoteFolders()
  const names = useMemo(() => new Map(folders.map((f) => [f.id, f.title || "Untitled"])), [folders])
  const { total = 0, more, at, show } = cards
  const pinned = more?.pinned ?? 0
  const sections = useMemo(
    () =>
      [
        { key: "pinned", heading: <SectionTitle className="mb-0">Pinned</SectionTitle>, count: pinned },
        { key: "recent", heading: pinned > 0 && <SectionTitle className="mt-8 mb-0">Recent</SectionTitle>, count: total - pinned },
      ].filter((s) => s.count > 0),
    [pinned, total],
  )
  const inFolder = (card: NoteCard) => (folder ? undefined : names.get(card.note.parent_id ?? ""))

  if (phone)
    return (
      <Rows count={total} height={92} keyOf={(i) => at(i)?.note.id ?? i} onRange={show}>
        {(i) => {
          const card = at(i)
          return card ? <Line card={card} folder={inFolder(card)} folders={folders} /> : <div className="h-23" />
        }}
      </Rows>
    )
  return (
    <Tiles
      sections={sections.map((s) => (s.heading ? s : { ...s, heading: undefined }))}
      across={fitting(216, 16)}
      gap={16}
      height={() => cardHeight}
      headingHeight={28}
      keyOf={(i) => at(i)?.note.id ?? i}
      onRange={show}
    >
      {(i) => {
        const card = at(i)
        return card ? <Card card={card} folder={inFolder(card)} folders={folders} /> : <div style={{ height: cardHeight }} />
      }}
    </Tiles>
  )
}

export function NoteLines({ cards }: { cards: NoteCard[] }) {
  const { data: folders = [] } = useNoteFolders()
  return cards.map((card) => (
    <Line key={card.note.id} card={card} folder={folders.find((f) => f.id === card.note.parent_id)?.title} folders={folders} />
  ))
}

function Picture({ of, className }: { of: NonNullable<NoteCard["picture"]>; className: string }) {
  const picture = usePicture(thumbUrl(of))
  return picture.src ? <img {...picture} alt="" loading="lazy" className={className} /> : null
}

type Shown = { card: NoteCard; folder?: string; folders: FolderEntity[] }

function About({ card: { note }, folder }: Pick<Shown, "card" | "folder">) {
  return (
    <span className="flex items-center gap-1.5 text-[12px] text-muted-foreground">
      {note.properties.pinned && <Pin aria-label="Pinned" className="size-3 shrink-0" />}
      {note.locked && <Lock aria-label="Hidden from AI" className="size-3 shrink-0" />}
      {folder && (
        <>
          <Folder className="size-3 shrink-0" />
          <span className="truncate">{folder}</span>
        </>
      )}
      <span className="ml-auto shrink-0 tabular-nums">{moment(note.updated_at)}</span>
    </span>
  )
}

const written = (note: NoteCard["note"]) => note.title || "Untitled"

function Card({ card, folder, folders }: Shown) {
  const { note, words, picture } = card
  return (
    <WithNoteMenu item={note} folders={folders}>
      <Link
        to="/notes/$noteId"
        params={{ noteId: note.id }}
        {...dragged(note)}
        style={{ height: cardHeight }}
        className="flex flex-col overflow-hidden rounded-xl border bg-card hover:border-input hover:shadow-lift"
      >
        {picture && <Picture of={picture} className="h-20 w-full shrink-0 object-cover" />}
        <span className="flex min-h-0 flex-1 flex-col p-4 pb-3">
          <span className="line-clamp-2 shrink-0 font-serif text-[18px] leading-6 font-medium">{written(note)}</span>
          <span className="mt-1 min-h-0 flex-1 overflow-hidden mask-b-from-60% text-[13px] leading-[1.15rem] break-words whitespace-pre-line text-muted-foreground">
            {words}
          </span>
          <span className="mt-2 block">
            <About card={card} folder={folder} />
          </span>
        </span>
      </Link>
    </WithNoteMenu>
  )
}

function Line({ card, folder, folders }: Shown) {
  const { note, words = "", picture } = card
  return (
    <WithNoteMenu item={note} folders={folders}>
      <Link to="/notes/$noteId" params={{ noteId: note.id }} className="-mx-2 flex min-h-20 gap-3 border-b px-2 py-3 active:bg-accent/60">
        <span className="min-w-0 flex-1">
          <span className="block truncate font-serif text-[18px] leading-7 font-medium">{written(note)}</span>
          <span className={cn("line-clamp-2 text-[14px] leading-5 text-muted-foreground", !words && "hidden")}>
            {words.replaceAll("\n", " ")}
          </span>
          <span className="mt-1.5 block">
            <About card={card} folder={folder} />
          </span>
        </span>
        {picture && <Picture of={picture} className="mt-1 size-17 shrink-0 rounded-md object-cover" />}
      </Link>
    </WithNoteMenu>
  )
}
