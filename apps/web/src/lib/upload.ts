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

  const put = async (n: number) => {
    const body = file.slice((n - 1) * up.chunk_size, n * up.chunk_size)
    for (let attempt = 1; ; attempt++) {
      let problem: ApiError | undefined
      try {
        const res = await fetch(`/api/v1/uploads/${up.id}/parts/${n}`, {
          method: "PUT",
          body,
          credentials: "same-origin",
          signal,
        })
        if (res.ok) {
          sent += body.size
          onProgress?.(sent / file.size)
          return
        }
        problem = new ApiError(res.status, await res.json().catch(() => undefined))
        if (res.status < 500 && res.status !== 408 && res.status !== 429) throw problem
      } catch (err) {
        if (signal?.aborted || err === problem) throw err
      }
      if (attempt >= tries) throw problem ?? new Error(`${file.name}: the connection keeps dropping`)
      await pause(1000 * 2 ** (attempt - 1), signal)
    }
  }

  try {
    await Promise.all(
      Array.from({ length: parallel }, async () => {
        for (let n = queue.shift(); n !== undefined; n = queue.shift()) await put(n)
      }),
    )
    return await unwrap(api.POST("/api/v1/uploads/{id}/finish", { ...path, signal }))
  } catch (err) {
    void api.DELETE("/api/v1/uploads/{id}", path)
    throw err
  }
}
