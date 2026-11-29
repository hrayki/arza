import { useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { toast } from "sonner"
import { api, ApiError, unwrap, type EntitySummary } from "@/api/client"
import { type Uploaded, uploadFile } from "@/lib/upload"

export type FileItem = EntitySummary & { created_at: string }

export const asFileItem = (e: EntitySummary): FileItem => ({
  ...e,
  created_at: new Date(parseInt(e.id.replace(/-/g, "").slice(0, 12), 16)).toISOString(),
})

export async function listAll(query: { type: string; parent_id?: string; root_only?: boolean }) {
  const out: EntitySummary[] = []
  for (let offset = 0; ; offset += 500) {
    const page = (await unwrap(api.GET("/api/v1/entities", { params: { query: { ...query, limit: 500, offset } } }))) ?? []
    out.push(...page)
    if (page.length < 500) return out
  }
}

export async function readText(id: string, bytes?: number) {
  const res = await fetch(fileUrl(id), { credentials: "same-origin", headers: bytes ? { Range: `bytes=0-${bytes - 1}` } : {} })
  if (!res.ok) throw new ApiError(res.status)
  return res.text()
}

export const filesKey = ["files"] as const

export const fileUrl = (id: string, variant: "content" | "thumb" | "preview" = "content", download = false) =>
  `/api/v1/files/${id}/${variant}${download ? "?download=1" : ""}`

export function fileMeta<T = unknown>(f: { metadata?: Record<string, unknown> }, key: string): T | undefined {
  return f.metadata?.[key] as T | undefined
}

export function formatSize(bytes?: number) {
  if (!bytes) return ""
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(0)} KB`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`
}

export function formatDuration(s?: number) {
  if (!s) return ""
  const m = Math.floor(s / 60)
  const sec = Math.round(s % 60)
  return m >= 60
    ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(sec).padStart(2, "0")}`
    : `${m}:${String(sec).padStart(2, "0")}`
}

export const kindLabel: Record<string, string> = {
  image: "Photo",
  pdf: "PDF",
  document: "Document",
  text: "Text",
  video: "Video",
  audio: "Audio",
  other: "File",
}

export type Picked = { file: File; path: string[] }

const junk = (name: string) => name.startsWith(".") || name === "Thumbs.db" || name === "desktop.ini"

export const canPickFolders = typeof HTMLInputElement !== "undefined" && "webkitdirectory" in HTMLInputElement.prototype

export function pickedFromInput(list: FileList): Picked[] {
  return Array.from(list).map((file) => ({ file, path: file.webkitRelativePath.split("/").slice(0, -1).filter(Boolean) }))
}

const readAll = (dir: FileSystemDirectoryEntry) =>
  new Promise<FileSystemEntry[]>((resolve, reject) => {
    const reader = dir.createReader()
    const out: FileSystemEntry[] = []
    const next = () =>
      reader.readEntries((batch) => {
        if (batch.length === 0) return resolve(out)
        out.push(...batch)
        next()
      }, reject)
    next()
  })

async function walk(entry: FileSystemEntry, path: string[], out: Picked[]) {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject))
    out.push({ file, path })
    return
  }
  for (const child of await readAll(entry as FileSystemDirectoryEntry)) await walk(child, [...path, entry.name], out)
}

/** What was dropped, folders walked to their files. The entries must be taken before the drop event returns. */
export function pickedFromDrop(data: DataTransfer): Promise<Picked[]> {
  const entries = Array.from(data.items)
    .filter((i) => i.kind === "file")
    .map((i) => i.webkitGetAsEntry?.())
  if (entries.some((e) => !e)) return Promise.resolve(Array.from(data.files).map((file) => ({ file, path: [] })))
  return (async () => {
    const out: Picked[] = []
    for (const entry of entries) await walk(entry!, [], out)
    return out
  })()
}

export function useUpload(folder?: string) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(0)
  const upload = async (picked: Picked[]) => {
    const files = picked.filter((p) => !junk(p.file.name) && !p.path.some(junk))
    if (files.length === 0) return []
    setBusy((n) => n + files.length)
    const done: Uploaded[] = []
    const made = new Map<string, string | undefined>([["", folder]])
    let failed = 0
    const known: string[] = []
    try {
      if (files.some((f) => f.path.length > 0)) {
        const existing = await listAll({ type: "file_folder" })
        const paths = [...new Set(files.flatMap((f) => f.path.map((_, i) => f.path.slice(0, i + 1).join("/"))))].sort(
          (a, b) => a.split("/").length - b.split("/").length,
        )
        for (const path of paths) {
          const parts = path.split("/")
          const title = parts.at(-1)!
          const parent = made.get(parts.slice(0, -1).join("/"))
          const found = existing.find((f) => f.title === title && (f.parent_id ?? undefined) === parent)
          const id =
            found?.id ?? (await unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title, parent_id: parent } }))).id
          made.set(path, id)
        }
        qc.invalidateQueries({ queryKey: ["file-folders"] })
      }
    } catch (err) {
      setBusy((n) => n - files.length)
      toast.error(err instanceof Error && err.message ? err.message : "Couldn't make the folders")
      return []
    }
    const queue = [...files]
    const worker = async () => {
      for (let f = queue.shift(); f; f = queue.shift()) {
        const name = f.file.name
        try {
          const res = await uploadFile(f.file, { folder: made.get(f.path.join("/")) })
          done.push(res)
          if (res.duplicate) known.push(name)
        } catch (err) {
          failed++
          if (failed <= 3) toast.error(err instanceof Error && err.message ? `${name}: ${err.message}` : `${name}: upload failed`)
        } finally {
          setBusy((n) => n - 1)
          qc.invalidateQueries({ queryKey: filesKey })
        }
      }
    }
    await Promise.all([worker(), worker(), worker()])
    if (failed > 3) toast.error(`${failed} files failed to upload`)
    if (known.length > 0)
      toast(known.length === 1 ? `${known[0]} is already in your files` : `${known.length} files were already in your files`)
    const added = done.length - known.length
    if (added > 0) toast.success(added === 1 ? "Uploaded" : `Uploaded ${added} files`)
    return done
  }
  return { upload, busy }
}
