import { useQueryClient } from "@tanstack/react-query"
import { Download, Loader2, Upload, X } from "lucide-react"
import { useRef, useState } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"

/** Import (an export of another Arza) and export (everything, as a zip). */
export function ImportExport() {
  const qc = useQueryClient()
  const [uploading, setUploading] = useState<number | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const xhr = useRef<XMLHttpRequest | null>(null)

  const upload = async (file: File) => {
    setUploading(0)
    // XMLHttpRequest rather than fetch: an export can take minutes to send, and only it reports how far it got.
    const res = await new Promise<{ ok: boolean; body: { imported?: number; error?: string; detail?: string } } | "cancelled" | null>(
      (resolve) => {
        const r = new XMLHttpRequest()
        xhr.current = r
        r.open("POST", "/api/v1/import")
        r.withCredentials = true
        r.setRequestHeader("Content-Type", "application/zip")
        r.upload.onprogress = (e) => e.lengthComputable && setUploading(e.loaded / e.total)
        r.onload = () => {
          let body = {}
          try {
            body = JSON.parse(r.responseText)
          } catch {
            /* not JSON */
          }
          resolve({ ok: r.status >= 200 && r.status < 300, body })
        }
        r.onerror = () => resolve(null)
        r.onabort = () => resolve("cancelled")
        r.send(file)
      },
    )
    xhr.current = null
    setUploading(null)
    if (res === "cancelled") return
    if (!res) {
      toast.error("The upload was interrupted")
      return
    }
    if (!res.ok) {
      toast.error(res.body.error ?? res.body.detail ?? "The import couldn't start")
      return
    }
    toast.success(`Imported: ${res.body.imported ?? 0} added`)
    qc.invalidateQueries()
  }

  return (
    <section className="rounded-xl border p-5">
      <h2 className="text-sm font-semibold">Import and export</h2>
      <input
        ref={input}
        type="file"
        accept=".zip"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0]
          e.target.value = ""
          if (f) void upload(f)
        }}
      />
      <div className="mt-4 flex flex-wrap items-center gap-2">
        {uploading === null ? (
          <Button variant="outline" onClick={() => input.current?.click()} title="Upload the zip another Arza exported">
            <Upload /> Import
          </Button>
        ) : (
          <>
            <Button variant="outline" disabled>
              <Loader2 className="animate-spin" />
              {uploading > 0 && uploading < 1 ? `Uploading… ${Math.round(uploading * 100)}%` : "Uploading…"}
            </Button>
            <Button variant="ghost" onClick={() => xhr.current?.abort()}>
              <X /> Cancel
            </Button>
          </>
        )}
        <Button asChild variant="outline" title="Full Arza backup zip (re-importable)">
          <a href="/api/v1/export" download>
            <Download /> Export backup
          </a>
        </Button>
        <Button asChild variant="outline" title="Markdown notes, files by real name, and calendar.ics">
          <a href="/api/v1/export?format=readable" download>
            <Download /> Export readable
          </a>
        </Button>
      </div>
    </section>
  )
}
