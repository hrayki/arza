import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download, File as FileIcon, Folder, FolderPlus, Grid, List, Lock, Trash2, Unlock, Upload, X } from "lucide-react"
import { useRef, useState } from "react"
import { toast } from "sonner"
import { api, unwrap, unwrapList } from "@/api/client"
import { Card, EmptyState, Page, PageHeader, PageTools } from "@/components/page"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { fmtBytes } from "@/lib/format"
import { cn } from "@/lib/utils"

type ActiveUpload = {
  name: string
  progress: number
  abort: () => void
}

export function FilesPage() {
  const qc = useQueryClient()
  const [folderId, setFolderId] = useState<string | null>(null)
  const [newFolderOpen, setNewFolderOpen] = useState(false)
  const [newFolderName, setNewFolderName] = useState("")
  const [view, setView] = useState<"list" | "gallery">("list")
  const [activeUpload, setActiveUpload] = useState<ActiveUpload | null>(null)
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const { data: folders = [] } = useQuery({
    queryKey: ["entities", "file_folder"],
    queryFn: () => unwrapList(api.GET("/api/v1/entities", { params: { query: { type: "file_folder", limit: 300 } } })),
  })

  const { data: files = [] } = useQuery({
    queryKey: ["entities", "file", folderId],
    queryFn: () =>
      unwrapList(
        api.GET("/api/v1/entities", {
          params: { query: { type: "file", parent_id: folderId ?? undefined, root_only: folderId === null, limit: 300 } },
        }),
      ),
  })

  const currentFolder = folders.find((f) => f.id === folderId)
  const childFolders = folders.filter((f) => (f.parent_id ?? null) === folderId)

  const createFolder = useMutation({
    mutationFn: (name: string) =>
      unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title: name, parent_id: folderId ?? undefined } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["entities", "file_folder"] }),
  })

  const toggleLock = useMutation({
    mutationFn: ({ id, locked }: { id: string; locked: boolean }) =>
      unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { locked } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["entities"] }),
  })

  const remove = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE("/api/v1/entities/{id}", { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["entities"] }),
  })

  const uploadFile = async (file: File) => {
    const controller = new AbortController()
    let uploadId: string | null = null
    setActiveUpload({
      name: file.name,
      progress: 0,
      abort: () => {
        controller.abort()
        if (uploadId) {
          void api.DELETE("/api/v1/uploads/{id}", { params: { path: { id: uploadId } } })
        }
      },
    })

    try {
      const started = await unwrap(
        api.POST("/api/v1/uploads", {
          body: { name: file.name, mime: file.type || "application/octet-stream", size: file.size, folder_id: folderId ?? undefined },
        }),
      )
      uploadId = started.id
      const chunkSize = started.chunk_size || 8 * 1024 * 1024
      const totalParts = Math.max(1, Math.ceil(file.size / chunkSize))

      for (let part = 1; part <= totalParts; part++) {
        if (controller.signal.aborted) throw new Error("Upload cancelled")
        const slice = file.slice((part - 1) * chunkSize, part * chunkSize)
        const res = await fetch(`/api/v1/uploads/${started.id}/parts/${part}`, {
          method: "PUT",
          body: slice,
          signal: controller.signal,
        })
        if (!res.ok) throw new Error(`Part ${part} failed`)
        setActiveUpload((prev) => (prev ? { ...prev, progress: Math.round((part / totalParts) * 100) } : null))
      }

      await unwrap(api.POST("/api/v1/uploads/{id}/finish", { params: { path: { id: started.id } } }))
      toast.success(`Uploaded ${file.name}`)
      void qc.invalidateQueries({ queryKey: ["entities"] })
    } catch (err) {
      if (!controller.signal.aborted) {
        toast.error(err instanceof Error ? err.message : "Upload failed")
      } else {
        toast.info("Upload cancelled")
      }
    } finally {
      setActiveUpload(null)
      if (fileInputRef.current) fileInputRef.current.value = ""
    }
  }

  const isPhotosView = view === "gallery" || currentFolder?.builtin === "photos"

  return (
    <Page>
      <PageHeader
        title={currentFolder ? currentFolder.title : "Files & photos"}
        count={files.length}
        actions={
          <>
            <input
              ref={fileInputRef}
              type="file"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) void uploadFile(f)
              }}
            />
            <Button variant="outline" size="sm" onClick={() => setNewFolderOpen((v) => !v)}>
              <FolderPlus className="size-4" />
              Folder
            </Button>
            <Button size="sm" onClick={() => fileInputRef.current?.click()} disabled={Boolean(activeUpload)}>
              <Upload className="size-4" />
              {activeUpload ? `Uploading ${activeUpload.progress}%` : "Upload"}
            </Button>
          </>
        }
      />

      <PageTools
        left={
          currentFolder ? (
            <Button variant="outline" size="sm" onClick={() => setFolderId(currentFolder.parent_id ?? null)}>
              Up one folder
            </Button>
          ) : null
        }
        right={
          <div className="flex items-center gap-1">
            <Button variant={view === "list" ? "secondary" : "ghost"} size="icon-sm" onClick={() => setView("list")} aria-label="List view">
              <List className="size-4" />
            </Button>
            <Button
              variant={view === "gallery" ? "secondary" : "ghost"}
              size="icon-sm"
              onClick={() => setView("gallery")}
              aria-label="Gallery view"
            >
              <Grid className="size-4" />
            </Button>
          </div>
        }
      />

      {newFolderOpen && (
        <Card className="mb-4 py-3">
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (newFolderName.trim()) {
                createFolder.mutate(newFolderName.trim())
                setNewFolderName("")
                setNewFolderOpen(false)
              }
            }}
            className="flex items-center gap-2"
          >
            <Input
              autoFocus
              value={newFolderName}
              onChange={(e) => setNewFolderName(e.target.value)}
              placeholder="New folder name"
              className="max-w-xs"
            />
            <Button type="submit" size="sm">
              Create
            </Button>
            <Button type="button" variant="ghost" size="sm" onClick={() => setNewFolderOpen(false)}>
              Cancel
            </Button>
          </form>
        </Card>
      )}

      {activeUpload && (
        <Card className="mb-4 flex items-center justify-between gap-3 py-3">
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium">
              Uploading {activeUpload.name} ({activeUpload.progress}%)
            </p>
            <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-secondary">
              <div className="h-full bg-azurite transition-all" style={{ width: `${activeUpload.progress}%` }} />
            </div>
          </div>
          <Button variant="outline" size="sm" onClick={activeUpload.abort}>
            <X className="size-3.5" />
            Cancel
          </Button>
        </Card>
      )}

      {childFolders.length > 0 && (
        <div className="mb-5 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {childFolders.map((f) => (
            <div
              key={f.id}
              className="flex items-center justify-between gap-2 rounded-xl border bg-card px-3.5 py-3 transition-colors hover:bg-accent/40"
            >
              <button type="button" onClick={() => setFolderId(f.id)} className="flex min-w-0 flex-1 items-center gap-2.5 text-left">
                <Folder className="size-4 shrink-0 text-azurite" />
                <span className="truncate text-sm font-medium">{f.title}</span>
              </button>
              <button
                type="button"
                onClick={() => toggleLock.mutate({ id: f.id, locked: !f.locked })}
                title={f.locked ? "Locked (hidden from AI)" : "Lock folder"}
                className="text-muted-foreground hover:text-foreground"
              >
                {f.locked ? <Lock className="size-3.5 text-vermilion" /> : <Unlock className="size-3.5" />}
              </button>
            </div>
          ))}
        </div>
      )}

      {files.length === 0 && childFolders.length === 0 ? (
        <EmptyState title="Empty folder" body="Upload documents, photos, archives, or audio files here." />
      ) : isPhotosView ? (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
          {files.map((f) => {
            const md = (f.metadata ?? {}) as Record<string, unknown>
            const isImg = md.kind === "image"
            return (
              <div key={f.id} className="group overflow-hidden rounded-xl border bg-card">
                <a href={`/api/v1/files/${f.id}/content`} target="_blank" rel="noreferrer" className="block aspect-square bg-secondary">
                  {isImg ? (
                    <img src={`/api/v1/files/${f.id}/thumb`} alt={f.title} loading="lazy" className="size-full object-cover" />
                  ) : (
                    <div className="flex size-full items-center justify-center">
                      <FileIcon className="size-8 text-muted-foreground" />
                    </div>
                  )}
                </a>
                <div className="flex items-center justify-between gap-1 px-2.5 py-2">
                  <span className="truncate text-xs font-medium">{f.title}</span>
                  <div className="flex shrink-0 items-center gap-1">
                    <button type="button" onClick={() => toggleLock.mutate({ id: f.id, locked: !f.locked })}>
                      {f.locked ? <Lock className="size-3.5 text-vermilion" /> : <Unlock className="size-3.5 text-muted-foreground" />}
                    </button>
                    <button type="button" onClick={() => remove.mutate(f.id)}>
                      <Trash2 className="size-3.5 text-muted-foreground hover:text-destructive" />
                    </button>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      ) : (
        <Card className="divide-y p-0">
          {files.map((f) => {
            const md = (f.metadata ?? {}) as Record<string, unknown>
            const size = typeof md.size === "number" ? md.size : 0
            return (
              <div key={f.id} className="flex items-center justify-between gap-3 px-4 py-3">
                <div className="flex min-w-0 items-center gap-3">
                  <FileIcon className={cn("size-4 shrink-0", f.locked ? "text-vermilion" : "text-azurite")} />
                  <div className="min-w-0">
                    <a
                      href={`/api/v1/files/${f.id}/content`}
                      target="_blank"
                      rel="noreferrer"
                      className="block truncate text-sm font-medium hover:underline"
                    >
                      {f.title}
                    </a>
                    <p className="text-xs text-muted-foreground tabular-nums">
                      {fmtBytes(size)}
                      {f.locked ? " · Locked (hidden from AI)" : ""}
                    </p>
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  <a href={`/api/v1/files/${f.id}/content?download=1`} className="rounded-md p-1.5 text-muted-foreground hover:bg-accent">
                    <Download className="size-4" />
                  </a>
                  <Button variant="ghost" size="icon-xs" onClick={() => toggleLock.mutate({ id: f.id, locked: !f.locked })}>
                    {f.locked ? <Lock className="size-3.5 text-vermilion" /> : <Unlock className="size-3.5 text-muted-foreground" />}
                  </Button>
                  <Button variant="ghost" size="icon-xs" onClick={() => remove.mutate(f.id)}>
                    <Trash2 className="size-3.5 text-muted-foreground" />
                  </Button>
                </div>
              </div>
            )
          })}
        </Card>
      )}
    </Page>
  )
}
