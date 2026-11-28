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

export function useUpload(folder?: string) {
  const qc = useQueryClient()
  const [busy, setBusy] = useState(0)
  const upload = async (list: FileList | File[]) => {
    const files = Array.from(list)
    if (files.length === 0) return []
    setBusy((n) => n + files.length)
    const done: Uploaded[] = []
    const queue = [...files]
    const worker = async () => {
      for (let f = queue.shift(); f; f = queue.shift()) {
        try {
          const res = await uploadFile(f, { folder })
          done.push(res)
          if (res.duplicate) toast(`${f.name} is already in your files`)
        } catch (err) {
          toast.error(err instanceof Error && err.message ? `${f.name}: ${err.message}` : `${f.name}: upload failed`)
        } finally {
          setBusy((n) => n - 1)
          qc.invalidateQueries({ queryKey: filesKey })
        }
      }
    }
    await Promise.all([worker(), worker(), worker()])
    if (done.length > 0) toast.success(done.length === 1 ? "Uploaded" : `Uploaded ${done.length} files`)
    return done
  }
  return { upload, busy }
}
