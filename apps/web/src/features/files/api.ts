import { ApiError, apiUrl } from "@/api/client"
import type { FileKind } from "@/api/schema"

export async function readText(id: string, bytes?: number) {
  const res = await fetch(contentUrl({ id }), { credentials: "same-origin", headers: bytes ? { Range: `bytes=0-${bytes - 1}` } : {} })
  if (!res.ok) throw new ApiError(res.status)
  return res.text()
}

export const downloadUrl = (id: string) => apiUrl("/api/v1/files/{id}/content", { id }, { download: "1" })

const versioned =
  (path: "/api/v1/files/{id}/content" | "/api/v1/files/{id}/preview" | "/api/v1/files/{id}/thumb") =>
  ({ id, version }: { id: string; version?: number | string }) =>
    apiUrl(path, { id }, version ? { v: String(version) } : {})

export const contentUrl = versioned("/api/v1/files/{id}/content")
export const previewUrl = versioned("/api/v1/files/{id}/preview")
export const thumbUrl = versioned("/api/v1/files/{id}/thumb")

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

export const kindLabel: Record<FileKind, string> = {
  image: "Photo",
  pdf: "PDF",
  document: "Document",
  text: "Text",
  video: "Video",
  audio: "Audio",
  other: "File",
}

export type Picked = { file: File; path: string[] }

export const junk = (name: string) => name.startsWith(".") || name === "Thumbs.db" || name === "desktop.ini"

export const canPickFolders = typeof HTMLInputElement !== "undefined" && "webkitdirectory" in HTMLInputElement.prototype

export function pickedFromInput(list: FileList | File[]): Picked[] {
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
