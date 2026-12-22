import { useQueryClient } from "@tanstack/react-query"
import { Download, Loader2, Upload, X } from "lucide-react"
import { useRef, useState } from "react"
import { toast } from "sonner"
import { ApiError } from "@/api/client"
import { Button } from "@/components/ui/button"

type Imported = { imported: number; already_here: number; left_out: { count: number; what: string }[] }

const items = (n: number) => `${n.toLocaleString()} ${n === 1 ? "item" : "items"}`

/** Import (an export of another Arza) and export (everything, as a zip). */
export function ImportExport() {
  const qc = useQueryClient()
  const [uploading, setUploading] = useState<number | null>(null)
  const [done, setDone] = useState<Imported | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const xhr = useRef<XMLHttpRequest | null>(null)

  const upload = async (file: File) => {
    setUploading(0)
    setDone(null)
    // XMLHttpRequest rather than fetch: an export can take minutes to send, and only it reports how far it got.
    const res = await new Promise<{ status: number; body: ReturnType<typeof JSON.parse> } | "cancelled" | null>((resolve) => {
      const r = new XMLHttpRequest()
      xhr.current = r
      r.open("POST", "/api/v1/import")
      r.withCredentials = true
      r.setRequestHeader("Content-Type", "application/zip")
      r.upload.onprogress = (e) => e.lengthComputable && setUploading(e.loaded / e.total)
      r.onload = () => {
        let body
        try {
          body = JSON.parse(r.responseText)
        } catch {
          /* not JSON */
        }
        resolve({ status: r.status, body })
      }
      r.onerror = () => resolve(null)
      r.onabort = () => resolve("cancelled")
      r.send(file)
    })
    xhr.current = null
    setUploading(null)
    if (res === "cancelled") return
    if (!res) {
      toast.error("The upload was interrupted")
      return
    }
    if (res.status >= 300) {
      toast.error(new ApiError(res.status, res.body).message)
      return
    }
    setDone(res.body as Imported)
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
        <Button asChild variant="outline" title="Everything in one zip that another Arza can import">
          <a href="/api/v1/export" download>
            <Download /> Export backup
          </a>
        </Button>
        <Button
          asChild
          variant="outline"
          title="Notes as Markdown, files under their own names, and calendar.ics. It can't be imported again."
        >
          <a href="/api/v1/export?format=readable" download>
            <Download /> Export readable
          </a>
        </Button>
      </div>
      {done && (
        <div role="status" className="mt-4 text-sm">
          <p>
            Imported {items(done.imported)}.
            {done.already_here > 0 && ` ${items(done.already_here)} ${done.already_here === 1 ? "was" : "were"} already here.`}
          </p>
          {done.left_out.length > 0 && (
            <>
              <p className="mt-3 text-muted-foreground">Left out or changed</p>
              <ul className="mt-1 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
                {done.left_out.map((l) => (
                  <li key={l.what} className="contents">
                    <span className="text-right tabular-nums">{l.count.toLocaleString()}</span>
                    <span>{l.what}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </section>
  )
}
