import { useQuery } from "@tanstack/react-query"
import { Link, Outlet } from "@tanstack/react-router"
import { formatDistanceToNow } from "date-fns"
import { NotebookPen, Plus } from "lucide-react"
import { api, unwrap } from "@/api/client"
import { keys } from "@/api/keys"
import { Page, PageHeader } from "@/components/page"
import { Teach } from "@/components/teach"
import { Button } from "@/components/ui/button"
import { useIsMobile } from "@/lib/use-mobile"
import { useNewNote } from "./new-note"
import { NoteTree } from "./note-tree"

const recent = 12

export function NotesLayout() {
  const mobile = useIsMobile()
  if (mobile) return <Outlet />
  return (
    <div className="flex h-full">
      <aside className="w-64 shrink-0 overflow-y-auto border-r">
        <NoteTree />
      </aside>
      <div className="h-full min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}

export function NotesHome() {
  const mobile = useIsMobile()
  if (!mobile) return <RecentNotes />
  return (
    <div className="h-full overflow-y-auto">
      <NoteTree />
    </div>
  )
}

function RecentNotes() {
  const newNote = useNewNote()
  const { data: notes } = useQuery({
    queryKey: keys.recentNotes,
    queryFn: () => unwrap(api.GET("/api/v1/entities", { params: { query: { type: ["note"], limit: recent } } })),
  })
  if (!notes) return null
  if (notes.length === 0)
    return (
      <div className="mx-auto max-w-2xl px-8 pt-16">
        <Teach
          icon={NotebookPen}
          title="No notes yet"
          actions={
            <Button size="sm" variant="outline" onClick={() => void newNote()}>
              <Plus className="size-3.5" /> New note
            </Button>
          }
        >
          Plans, lists, meeting notes, journal pages.
        </Teach>
      </div>
    )
  return (
    <Page>
      <PageHeader
        title="Recently edited"
        level={2}
        actions={
          <Button size="sm" onClick={() => void newNote()}>
            <Plus className="size-3.5" /> New note
          </Button>
        }
      />
      <div className="grid grid-cols-[repeat(auto-fill,minmax(220px,1fr))] gap-4">
        {notes.map((n) => (
          <Link
            key={n.id}
            to="/notes/$noteId"
            params={{ noteId: n.id }}
            className="flex min-h-28 flex-col rounded-xl border bg-card p-4 hover:bg-accent/40"
          >
            <span className="line-clamp-2 font-medium">{n.title || "Untitled"}</span>
            {n.snippet && <span className="mt-1 line-clamp-3 text-xs text-muted-foreground">{n.snippet}</span>}
            <span className="mt-auto pt-3 text-xs text-muted-foreground">
              {formatDistanceToNow(new Date(n.updated_at), { addSuffix: true })}
            </span>
          </Link>
        ))}
      </div>
      <p className="mt-8 text-xs text-muted-foreground">
        <kbd className="rounded-[3px] border px-1">Alt N</kbd> new note · <kbd className="rounded-[3px] border px-1">Ctrl K</kbd> search or
        add
      </p>
    </Page>
  )
}
