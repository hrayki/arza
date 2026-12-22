import { api, ApiError, unwrap, type EntitySummary } from "@/api/client"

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

type Versioned = { id: string; version?: number | string }

const versioned =
  (variant: "content" | "thumb" | "preview") =>
  ({ id, version }: Versioned) =>
    fileUrl(id, variant) + (version ? `?v=${encodeURIComponent(version)}` : "")

export const contentUrl = versioned("content")
export const previewUrl = versioned("preview")
export const thumbUrl = versioned("thumb")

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
