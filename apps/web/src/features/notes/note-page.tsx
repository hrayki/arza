import { Link, useParams, useSearch } from "@tanstack/react-router"
import {
  CodeXml,
  ChevronRight,
  Heading,
  Link2,
  ListChecks,
  Lock,
  MoreHorizontal,
  Paperclip,
  Pin,
  Plus,
  Printer,
  Sigma,
  Table2,
} from "lucide-react"
import { useEffect, useMemo, useRef, useState, type RefObject } from "react"
import { ApiError } from "@/api/client"
import { useEntity, useNoteFolders } from "@/api/hooks"
import type { NoteEntity } from "@/api/schema"
import { EntityLinks } from "@/components/entity-links"
import { BackLink, barButton, Page, TopBar } from "@/components/page"
import { Missing } from "@/components/route-error"
import { SaveIndicator, SaveNotice } from "@/components/saving"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { dropdownParts } from "@/components/ui/menu-parts"
import { BodyEditor } from "@/features/editor/lazy-editor"
import type { Insertion } from "@/features/editor/insert"
import type { MarkdownEditorHandle } from "@/features/editor/markdown-editor"
import { useDocumentTitle } from "@/lib/document-title"
import { useEdits, useUnsaved } from "@/lib/editing"
import { pickFiles } from "@/lib/pick-files"
import { pathTo } from "./folders"
import { takeTyped, typedPastTitle } from "./new-note"
import { NoteMenu } from "./note-menu"

const back = <BackLink to="/notes" label="Notes" className="flex size-11 items-center justify-center text-foreground md:hidden" iconOnly />

export function NotePage() {
  const { noteId } = useParams({ from: "/app/notes/$noteId" })
  const { data: note, error } = useEntity(noteId)
  const unsaved = useUnsaved().some((e) => e.id === noteId)
  useDocumentTitle(note ? note.title || "Untitled" : undefined)
  if (error instanceof ApiError && error.status === 404 && !(note && unsaved))
    return (
      <Page bar={<TopBar back={back} />}>
        <Missing what="note" to="/notes" place="Notes" />
      </Page>
    )
  if (note?.type !== "note") return <Page bar={<TopBar back={back} />}>{null}</Page>
  return <NoteEditor key={noteId} note={note} />
}

function NoteEditor({ note }: { note: NoteEntity }) {
  const { focus } = useSearch({ from: "/app/notes/$noteId" })
  const edits = useEdits(note)
  const editor = useRef<MarkdownEditorHandle>(null)
  const [inWords, setInWords] = useState(() => focus !== "title" || typedPastTitle(note.id))
  const [writes] = useState(() => !matchMedia("(pointer: coarse)").matches || !edits.text("body"))
  const intoWords = () => {
    setInWords(true)
    editor.current?.focus()
  }

  useEffect(() => {
    const typed = takeTyped(note.id)
    if (typed?.title || typed?.body)
      edits.putBack({
        ...(typed.title && { title: edits.text("title") + typed.title }),
        ...(typed.body && { body: edits.text("body") + typed.body }),
      })
  }, [note.id, edits])

  return (
    <Page
      className="mx-auto max-w-[49rem] pt-8 pb-[25vh] max-md:pt-4 print:pb-0"
      bar={
        <>
          <TopBar back={back}>
            <SaveIndicator edits={edits} />
            <InsertMenu editor={editor} />
            <NoteActions note={note} editor={editor} />
          </TopBar>
          <SaveNotice edits={edits} className="mx-auto w-full max-w-[44rem] max-md:rounded-none" />
        </>
      }
    >
      <Whereabouts note={note} />
      <textarea
        rows={1}
        value={edits.text("title")}
        aria-label="Title"
        autoFocus={!inWords}
        placeholder="Untitled"
        onChange={(e) => edits.edit({ title: e.target.value.replace(/\s*\n\s*/g, " ") })}
        onKeyDown={(e) => {
          const down = e.key === "ArrowDown" && e.currentTarget.selectionEnd === e.currentTarget.value.length
          if ((e.key !== "Enter" && !down) || e.nativeEvent.isComposing) return
          e.preventDefault()
          intoWords()
        }}
        className="field-sizing-content block w-full resize-none bg-transparent font-serif text-[40px] leading-[1.3] font-medium tracking-tight outline-none placeholder:text-muted-foreground/80 max-md:text-[32px]"
      />
      <div className="mt-3 max-md:mt-1.5">
        <BodyEditor
          ref={editor}
          edits={edits}
          autoFocus={inWords && writes}
          look="page"
          placeholder="Write here. Type [[ to link something."
        />
      </div>
      <EntityLinks entityId={note.id} className="mt-8" />
    </Page>
  )
}

const insertions: { what: Insertion; label: string; icon: typeof Pin; keys?: string }[] = [
  { what: "checklist", label: "Checklist", icon: ListChecks, keys: "- [ ]" },
  { what: "heading", label: "Heading", icon: Heading, keys: "##" },
  { what: "link", label: "Link to something here", icon: Link2, keys: "[[" },
  { what: "table", label: "Table", icon: Table2 },
  { what: "maths", label: "Maths", icon: Sigma, keys: "$$" },
  { what: "code", label: "Code", icon: CodeXml, keys: "```" },
]

function InsertMenu({ editor }: { editor: RefObject<MarkdownEditorHandle | null> }) {
  const chosen = useRef<Insertion | "file">(undefined)
  return (
    <DropdownMenu onOpenChange={(open) => open && (chosen.current = undefined)}>
      <DropdownMenuTrigger asChild>
        <button className={barButton} title="Insert" aria-label="Insert">
          <Plus />
          <span className="max-md:hidden">Insert</span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-60"
        onCloseAutoFocus={(e) => {
          if (!chosen.current) return
          e.preventDefault()
          if (chosen.current !== "file") editor.current?.insert(chosen.current)
        }}
      >
        <DropdownMenuItem
          onSelect={() => {
            chosen.current = "file"
            void pickFiles().then((files) => editor.current?.attach(files))
          }}
        >
          <Paperclip />
          Picture or file
        </DropdownMenuItem>
        {insertions.map(({ what, label, icon: Icon, keys }) => (
          <DropdownMenuItem key={what} onSelect={() => (chosen.current = what)}>
            <Icon />
            <span className="flex-1">{label}</span>
            {keys && <span className="font-mono text-xs text-muted-foreground max-md:hidden">{keys}</span>}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function NoteActions({ note, editor }: { note: NoteEntity; editor: RefObject<MarkdownEditorHandle | null> }) {
  const { data: folders = [] } = useNoteFolders()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className={barButton} title="More" aria-label="More">
          <MoreHorizontal />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <NoteMenu parts={dropdownParts} item={note} folders={folders}>
          <DropdownMenuItem onSelect={() => setTimeout(() => editor.current?.print())}>
            <Printer />
            Print
          </DropdownMenuItem>
          <DropdownMenuSeparator />
        </NoteMenu>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Whereabouts({ note }: { note: NoteEntity }) {
  const { data } = useNoteFolders()
  const path = useMemo(() => pathTo(data ?? [], note.parent_id), [data, note.parent_id])
  const marks = [
    note.properties.pinned && { key: "pinned", icon: Pin, says: "Pinned" },
    note.locked && { key: "locked", icon: Lock, says: "Hidden from AI" },
  ].filter((m) => !!m)
  if (path.length === 0 && marks.length === 0) return null
  return (
    <div className="mb-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-muted-foreground print:hidden">
      {path.length > 0 && (
        <nav aria-label="Folder" className="flex min-w-0 items-center gap-1">
          {path.map((f, i) => (
            <span key={f.id} className="flex min-w-0 items-center gap-1">
              {i > 0 && <ChevronRight className="size-3.5 shrink-0 opacity-60" />}
              <Link
                to="/notes"
                search={{ folder: f.id }}
                className="relative truncate hover:text-foreground hover:underline max-md:before:absolute max-md:before:inset-x-0 max-md:before:-inset-y-3"
              >
                {f.title || "Untitled"}
              </Link>
            </span>
          ))}
        </nav>
      )}
      {marks.map(({ key, icon: Icon, says }) => (
        <span key={key} className="flex shrink-0 items-center gap-1">
          <Icon className="size-3.5" />
          {says}
        </span>
      ))}
    </div>
  )
}
