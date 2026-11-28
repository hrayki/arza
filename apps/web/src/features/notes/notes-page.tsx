import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import "katex/dist/katex.min.css"
import { Eye, FileText, Folder, FolderPlus, Lock, Pencil, Pin, Plus, Trash2, Unlock } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import ReactMarkdown from "react-markdown"
import rehypeKatex from "rehype-katex"
import remarkGfm from "remark-gfm"
import remarkMath from "remark-math"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { EmptyState, Page, PageHeader } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { cn } from "@/lib/utils"

const LAST_NOTE_KEY = "arza:last-note-id"

export function NotesPage() {
  const qc = useQueryClient()
  const [selectedId, setSelectedId] = useState<string | null>(() => {
    const param = new URLSearchParams(window.location.search).get("id")
    return param || localStorage.getItem(LAST_NOTE_KEY)
  })
  const [activeFolder, setActiveFolder] = useState<string | null>(null)
  const [newFolderOpen, setNewFolderOpen] = useState(false)
  const [newFolderName, setNewFolderName] = useState("")
  const [titleDraft, setTitleDraft] = useState("")
  const [bodyDraft, setBodyDraft] = useState("")
  const [preview, setPreview] = useState(false)
  const [dirty, setDirty] = useState(false)
  const editorRef = useRef<HTMLTextAreaElement | null>(null)

  const { data: folders = [] } = useQuery({
    queryKey: ["entities", "folder"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "folder", limit: 200 } } })),
  })

  const { data: notes = [] } = useQuery({
    queryKey: ["entities", "note"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "note", limit: 500 } } })),
  })

  useEffect(() => {
    if (notes.length === 0) return
    if (!selectedId || !notes.some((n) => n.id === selectedId)) {
      setSelectedId(notes[0].id)
    }
  }, [notes, selectedId])

  useEffect(() => {
    if (selectedId) localStorage.setItem(LAST_NOTE_KEY, selectedId)
  }, [selectedId])

  const detailQuery = useQuery({
    queryKey: ["entity", selectedId],
    enabled: Boolean(selectedId),
    queryFn: () => unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id: selectedId! } } })),
  })

  const loadedEntity = detailQuery.data?.entity
  const loadedIdRef = useRef<string | null>(null)

  useEffect(() => {
    if (!loadedEntity || loadedIdRef.current === loadedEntity.id) return
    loadedIdRef.current = loadedEntity.id
    setTitleDraft(loadedEntity.title)
    setBodyDraft(loadedEntity.body ?? "")
    setDirty(false)
    requestAnimationFrame(() => {
      const el = editorRef.current
      if (el) {
        const end = el.value.length
        el.focus()
        el.setSelectionRange(end, end)
      }
    })
  }, [loadedEntity])

  const createNote = useMutation({
    mutationFn: () =>
      unwrap(
        api.POST("/api/v1/entities", {
          body: { type: "note", title: "Untitled note", body: "", parent_id: activeFolder ?? undefined },
        }),
      ),
    onSuccess: (created) => {
      loadedIdRef.current = null
      setSelectedId(created.id)
      setPreview(false)
      void qc.invalidateQueries({ queryKey: ["entities", "note"] })
    },
  })

  const createFolder = useMutation({
    mutationFn: (name: string) => unwrap(api.POST("/api/v1/entities", { body: { type: "folder", title: name } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["entities", "folder"] }),
  })

  const saveNote = useMutation({
    mutationFn: (patch: { title?: string; body?: string; locked?: boolean; pinned?: boolean }) => {
      if (!selectedId) throw new Error("No note selected")
      return unwrap(
        api.PATCH("/api/v1/entities/{id}", {
          params: { path: { id: selectedId } },
          body: {
            title: patch.title,
            body: patch.body,
            locked: patch.locked,
            properties: patch.pinned !== undefined ? { pinned: patch.pinned } : undefined,
          },
        }),
      )
    },
    onSuccess: () => {
      setDirty(false)
      void qc.invalidateQueries({ queryKey: ["entities", "note"] })
      void qc.invalidateQueries({ queryKey: ["entity", selectedId] })
    },
    onError: (err) => toast.error(err instanceof Error ? err.message : "Could not save note"),
  })

  const deleteNote = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: () => {
      loadedIdRef.current = null
      setSelectedId(null)
      void qc.invalidateQueries({ queryKey: ["entities", "note"] })
    },
  })

  useEffect(() => {
    if (!dirty || !selectedId) return
    const timer = window.setTimeout(() => {
      saveNote.mutate({ title: titleDraft, body: bodyDraft })
    }, 600)
    return () => window.clearTimeout(timer)
  }, [dirty, titleDraft, bodyDraft, selectedId])

  const filteredNotes = notes
    .filter((n) => (activeFolder ? n.parent_id === activeFolder : true))
    .sort((a, b) => Number(Boolean(b.properties?.pinned)) - Number(Boolean(a.properties?.pinned)))

  const isPinned = Boolean(loadedEntity?.properties?.pinned)

  return (
    <Page className="px-6 pt-4 pb-8 max-md:px-4">
      <PageHeader
        title="Notes"
        count={notes.length}
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => setNewFolderOpen((v) => !v)}>
              <FolderPlus className="size-4" />
              Folder
            </Button>
            <Button size="sm" onClick={() => createNote.mutate()}>
              <Plus className="size-4" />
              New note
            </Button>
          </>
        }
      />

      <div className="grid min-h-[70vh] gap-5 md:grid-cols-12">
        <div className="space-y-3 md:col-span-4 lg:col-span-3">
          {newFolderOpen && (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (newFolderName.trim()) {
                  createFolder.mutate(newFolderName.trim())
                  setNewFolderName("")
                  setNewFolderOpen(false)
                }
              }}
              className="flex gap-1.5 rounded-xl border bg-card p-2"
            >
              <Input
                autoFocus
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="Folder name"
                className="h-8 text-sm"
              />
              <Button type="submit" size="sm">
                Add
              </Button>
            </form>
          )}
          {folders.length > 0 && (
            <div className="space-y-0.5 rounded-xl border bg-card p-2">
              <button
                type="button"
                onClick={() => setActiveFolder(null)}
                className={cn(
                  "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm",
                  activeFolder === null ? "bg-accent font-medium" : "text-muted-foreground hover:bg-accent/50",
                )}
              >
                <Folder className="size-3.5" />
                All notes
              </button>
              {folders.map((f) => (
                <button
                  key={f.id}
                  type="button"
                  onClick={() => setActiveFolder(f.id)}
                  className={cn(
                    "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm",
                    activeFolder === f.id ? "bg-accent font-medium" : "text-muted-foreground hover:bg-accent/50",
                  )}
                >
                  <Folder className="size-3.5" />
                  <span className="truncate">{f.title}</span>
                </button>
              ))}
            </div>
          )}

          <div className="max-h-[62vh] space-y-1 overflow-y-auto rounded-xl border bg-card p-2">
            {filteredNotes.length === 0 ? (
              <p className="p-4 text-center text-sm text-muted-foreground">No notes yet</p>
            ) : (
              filteredNotes.map((n) => (
                <button
                  key={n.id}
                  type="button"
                  onClick={() => {
                    loadedIdRef.current = null
                    setSelectedId(n.id)
                  }}
                  className={cn(
                    "flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-sm",
                    selectedId === n.id ? "bg-accent font-medium text-foreground" : "text-muted-foreground hover:bg-accent/50",
                  )}
                >
                  <FileText className="size-3.5 shrink-0" />
                  <span className="flex-1 truncate">{n.title || "Untitled"}</span>
                  {Boolean(n.properties?.pinned) && <Pin className="size-3 shrink-0 text-vermilion" />}
                  {n.locked && <Lock className="size-3 shrink-0 text-muted-foreground" />}
                </button>
              ))
            )}
          </div>
        </div>

        <div className="flex flex-col rounded-xl border bg-card p-5 md:col-span-8 lg:col-span-9">
          {!loadedEntity ? (
            <EmptyState
              title="No note selected"
              body="Pick a note or create a new one. Supports markdown and KaTeX math ($...$ and $$...$$)."
              action={
                <Button onClick={() => createNote.mutate()}>
                  <Plus className="size-4" />
                  New note
                </Button>
              }
            />
          ) : (
            <>
              <div className="mb-3 flex items-center gap-2 border-b pb-3">
                <Input
                  value={titleDraft}
                  onChange={(e) => {
                    setTitleDraft(e.target.value)
                    setDirty(true)
                  }}
                  placeholder="Note title"
                  className="border-0 px-0 font-serif text-[24px] font-medium shadow-none focus-visible:ring-0"
                />
                <span className="text-xs text-muted-foreground">{saveNote.isPending ? "Saving..." : dirty ? "Unsaved" : "Saved"}</span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={() => saveNote.mutate({ pinned: !isPinned })}
                  title={isPinned ? "Unpin" : "Pin"}
                >
                  <Pin className={cn("size-4", isPinned && "text-vermilion")} />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={() => saveNote.mutate({ locked: !loadedEntity.locked })}
                  title={loadedEntity.locked ? "Unlock (allow AI)" : "Lock (hide from AI)"}
                >
                  {loadedEntity.locked ? <Lock className="size-4 text-vermilion" /> : <Unlock className="size-4" />}
                </Button>
                <Button variant="ghost" size="icon-sm" onClick={() => setPreview((v) => !v)} title={preview ? "Edit" : "Preview"}>
                  {preview ? <Pencil className="size-4" /> : <Eye className="size-4" />}
                </Button>
                <Button variant="ghost" size="icon-sm" onClick={() => deleteNote.mutate(loadedEntity.id)} title="Delete note">
                  <Trash2 className="size-4 text-destructive" />
                </Button>
              </div>

              {preview ? (
                <div className="prose max-w-none flex-1 overflow-y-auto font-serif text-[17px] leading-relaxed">
                  <ReactMarkdown remarkPlugins={[remarkGfm, remarkMath]} rehypePlugins={[rehypeKatex]}>
                    {bodyDraft || "*Empty note*"}
                  </ReactMarkdown>
                </div>
              ) : (
                <Textarea
                  ref={editorRef}
                  value={bodyDraft}
                  onChange={(e) => {
                    setBodyDraft(e.target.value)
                    setDirty(true)
                  }}
                  placeholder="Write in markdown... Use $E=mc^2$ for math."
                  className="min-h-[55vh] flex-1 resize-none border-0 p-0 font-serif text-[17px] leading-relaxed shadow-none focus-visible:ring-0"
                />
              )}
            </>
          )}
        </div>
      </div>
    </Page>
  )
}
