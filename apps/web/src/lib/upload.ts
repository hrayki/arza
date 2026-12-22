import { api, ApiError, unwrap } from "@/api/client"
import type { components } from "@/api/schema"

export type Uploaded = components["schemas"]["FinishUploadResponse"]

const parallel = 3
const tries = 6

const pause = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    const t = setTimeout(resolve, ms)
    signal?.addEventListener("abort", () => {
      clearTimeout(t)
      reject(signal.reason)
    })
  })

async function again<T>(name: string, signal: AbortSignal | undefined, attempt: () => Promise<T>): Promise<T> {
  for (let n = 1; ; n++) {
    signal?.throwIfAborted()
    try {
      return await attempt()
    } catch (err) {
      const answered = err instanceof ApiError
      if (signal?.aborted || (answered && err.status < 500 && err.status !== 408 && err.status !== 429)) throw err
      if (n >= tries) throw answered ? err : new Error(`${name}: the connection keeps dropping`)
    }
    await pause(1000 * 2 ** (n - 1), signal)
  }
}

// Sends a file in chunks, a few at once; a chunk that fails is sent again, so a dropped connection costs one chunk,
// not the whole file.
export async function uploadFile(
  file: File,
  opts: { folder?: string; onProgress?: (fraction: number) => void; signal?: AbortSignal } = {},
): Promise<Uploaded> {
  const { signal, onProgress } = opts
  const up = await unwrap(
    api.POST("/api/v1/uploads", {
      body: { name: file.name, size: file.size, mime: file.type || undefined, folder_id: opts.folder },
      signal,
    }),
  )
  const path = { params: { path: { id: up.id } } }
  const chunks = Math.max(1, Math.ceil(file.size / up.chunk_size))
  const queue = Array.from({ length: chunks }, (_, i) => i + 1)
  let sent = 0
  onProgress?.(0)

  const partial = new Map<number, number>()
  const report = () => onProgress?.(file.size ? Math.min(1, (sent + [...partial.values()].reduce((a, b) => a + b, 0)) / file.size) : 1)

  const send = (n: number, body: Blob) =>
    new Promise<{ status: number; problem?: unknown }>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      const stop = () => xhr.abort()
      xhr.open("PUT", `/api/v1/uploads/${up.id}/parts/${n}`)
      xhr.upload.onprogress = (e) => {
        partial.set(n, e.loaded)
        report()
      }
      xhr.onload = () => {
        let problem: unknown
        try {
          problem = xhr.status >= 400 ? JSON.parse(xhr.responseText) : undefined
        } catch {
          problem = undefined
        }
        resolve({ status: xhr.status, problem })
      }
      xhr.onerror = () => reject(new TypeError("Network error"))
      xhr.onabort = () => reject(signal?.reason ?? new DOMException("Aborted", "AbortError"))
      xhr.onloadend = () => signal?.removeEventListener("abort", stop)
      signal?.addEventListener("abort", stop)
      xhr.send(body)
    })

  const put = (n: number) =>
    again(file.name, signal, async () => {
      const body = file.slice((n - 1) * up.chunk_size, n * up.chunk_size)
      try {
        const res = await send(n, body)
        if (res.status >= 300) throw new ApiError(res.status, res.problem as ConstructorParameters<typeof ApiError>[1])
        sent += body.size
      } finally {
        partial.delete(n)
        report()
      }
    })

  try {
    await Promise.all(
      Array.from({ length: parallel }, async () => {
        for (let n = queue.shift(); n !== undefined; n = queue.shift()) await put(n)
      }),
    )
    return await again(file.name, signal, () => unwrap(api.POST("/api/v1/uploads/{id}/finish", { ...path, signal })))
  } catch (err) {
    void api.DELETE("/api/v1/uploads/{id}", path)
    throw err
  }
}
