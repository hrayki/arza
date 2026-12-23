import { useQueryClient } from "@tanstack/react-query"
import { Download, Loader2, Upload } from "lucide-react"
import { useRef, useState } from "react"
import { toast } from "sonner"
import { ApiError, apiUrl } from "@/api/client"
import { refresh } from "@/api/keys"
import type { ImportResult } from "@/api/schema"
import { Button } from "@/components/ui/button"
import { pickFiles } from "@/lib/pick-files"
import { counted, plural } from "@/lib/utils"
import { Part, Row } from "./row"

export function Copies() {
  const qc = useQueryClient()
  const [uploading, setUploading] = useState<number | null>(null)
  const [done, setDone] = useState<ImportResult | null>(null)
  const xhr = useRef<XMLHttpRequest | null>(null)

  const upload = async (file: File) => {
    setUploading(0)
    setDone(null)
    const sent = new Promise<ImportResult | undefined>((resolve, reject) => {
      const r = new XMLHttpRequest()
      xhr.current = r
      r.open("POST", apiUrl("/api/v1/import", {}))
      r.withCredentials = true
      r.setRequestHeader("Content-Type", "application/zip")
      r.upload.onprogress = (e) => e.lengthComputable && setUploading(e.loaded / e.total)
      r.onload = () => {
        let body
        try {
          body = JSON.parse(r.responseText)
        } catch {
          body = undefined
        }
        if (r.status < 300) resolve(body)
        else reject(new ApiError(r.status, body))
      }
      r.onerror = () => reject(new Error("The upload was interrupted"))
      r.onabort = () => resolve(undefined)
      r.send(file)
    })
    try {
      const result = await sent
      if (!result) return
      setDone(result)
      refresh(qc, "import")
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "The upload was interrupted")
    } finally {
      xhr.current = null
      setUploading(null)
    }
  }

  return (
    <Part id="copies">
      <Row
        id="backup"
        detail="Everything in Arza in one zip, which another Arza can import."
        action={
          <Button asChild size="sm" variant="outline">
            <a href={apiUrl("/api/v1/export", {})} download>
              <Download /> Download
            </a>
          </Button>
        }
      />
      <Row
        id="readable"
        detail="Notes as Markdown, files under their own names, and calendar.ics. For other programs: Arza can't import it again."
        action={
          <Button asChild size="sm" variant="outline">
            <a href={apiUrl("/api/v1/export", {}, { format: "readable" })} download>
              <Download /> Download
            </a>
          </Button>
        }
      />
      <Row
        id="import"
        detail="The zip another Arza made. It adds to what's here, and replaces nothing."
        action={
          uploading === null ? (
            <Button
              size="sm"
              variant="outline"
              onClick={() => void pickFiles({ accept: ".zip" }).then(([file]) => (file ? upload(file) : undefined))}
            >
              <Upload /> Choose the zip
            </Button>
          ) : (
            <>
              <span className="flex items-center gap-2 text-[13px] text-muted-foreground tabular-nums">
                <Loader2 className="size-4 animate-spin" />
                {uploading < 1 ? `Uploading ${Math.round(uploading * 100)}%` : "Importing…"}
              </span>
              <Button size="sm" variant="outline" onClick={() => xhr.current?.abort()}>
                Cancel
              </Button>
            </>
          )
        }
      >
        {done && (
          <div role="status" className="rounded-xl bg-muted p-4 text-sm">
            <p>
              {plural(done.imported, "item")} imported.
              {done.already_here > 0 && ` ${plural(done.already_here, "item")} ${done.already_here === 1 ? "was" : "were"} already here.`}
            </p>
            {done.left_out.length > 0 && (
              <>
                <p className="mt-3 text-muted-foreground">Left out or changed</p>
                <ul className="mt-1 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1">
                  {done.left_out.map((l) => (
                    <li key={l.what} className="contents">
                      <span className="text-right tabular-nums">{counted(l.count)}</span>
                      <span>{l.what}</span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </div>
        )}
      </Row>
    </Part>
  )
}
