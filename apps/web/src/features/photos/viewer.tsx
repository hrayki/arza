import { Link } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight, Download, FolderOpen, Heart, RotateCw, Trash2, X } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { toast } from "sonner"
import { useDeleteEntity } from "@/api/hooks"
import type { PhotoItem } from "@/api/schema"
import { confirmAction } from "@/components/confirm"
import { contentUrl, downloadUrl, previewUrl, thumbUrl } from "@/features/files/api"
import { cn } from "@/lib/utils"
import { useRotatePhoto, useTogglePhotoFavourite } from "./api"
import { MoveToAlbum } from "./move-menu"

const when = (iso: string) =>
  new Date(iso).toLocaleString(undefined, {
    weekday: "short",
    day: "numeric",
    month: "long",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  })

export function PhotoViewer({
  photos,
  index,
  onIndex,
  onClose,
}: {
  photos: PhotoItem[]
  index: number
  onIndex: (i: number) => void
  onClose: () => void
}) {
  const p = photos[index]
  const remove = useDeleteEntity()
  const fav = useTogglePhotoFavourite()
  const rotate = useRotatePhoto()
  const [localFav, setLocalFav] = useState<Record<string, boolean>>({})
  const [localVer, setLocalVer] = useState<Record<string, string>>({})
  const touch = useRef<number | null>(null)
  const go = (d: number) => {
    const i = index + d
    if (i >= 0 && i < photos.length) onIndex(i)
  }
  const zoom = useZoom(p?.id)
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose()
      else if (e.key === "ArrowLeft") go(-1)
      else if (e.key === "ArrowRight") go(1)
    }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  })
  useEffect(() => {
    for (const n of [photos[index + 1], photos[index - 1]]) if (n?.kind === "image") new Image().src = previewUrl(n)
  }, [index, photos])
  if (!p) return null
  const isFav = p.id in localFav ? localFav[p.id] : Boolean(p.favourite)
  const effective: PhotoItem = { ...p, version: localVer[p.id] ?? p.version }
  const action = "rounded-full p-2 text-white/85 hover:bg-white/15 hover:text-white disabled:opacity-40"
  return (
    <div
      className="fixed inset-0 z-50 flex flex-col bg-black"
      onTouchStart={(e) => (touch.current = e.touches.length === 1 && !zoom.zoomed ? e.touches[0].clientX : null)}
      onTouchEnd={(e) => {
        if (touch.current == null || zoom.zoomed) return
        const dx = e.changedTouches[0].clientX - touch.current
        touch.current = null
        if (Math.abs(dx) > 50) go(dx < 0 ? 1 : -1)
      }}
    >
      <div className="flex items-center gap-1 px-2 py-2 text-white">
        <button className={action} onClick={onClose} aria-label="Close">
          <X className="size-5" />
        </button>
        <div className="min-w-0 flex-1 px-1">
          <div className="truncate text-sm font-medium">{when(p.taken_at)}</div>
        </div>
        <button
          className={action}
          aria-label={isFav ? "Remove from favourites" : "Favourite"}
          title={isFav ? "Remove from favourites" : "Favourite"}
          onClick={() => {
            const next = !isFav
            setLocalFav((m) => ({ ...m, [p.id]: next }))
            fav.mutate({ id: p.id, favourite: next }, { onError: () => setLocalFav((m) => ({ ...m, [p.id]: !next })) })
          }}
        >
          <Heart className={cn("size-5", isFav && "fill-current text-(--rubric)")} />
        </button>
        {p.kind === "image" && (
          <button
            className={action}
            disabled={rotate.isPending}
            aria-label="Rotate clockwise"
            title="Rotate 90°"
            onClick={() =>
              rotate.mutate(
                { id: p.id, degrees: 90 },
                {
                  onSuccess: (updated) => {
                    if (updated.version) setLocalVer((m) => ({ ...m, [p.id]: updated.version! }))
                  },
                  onError: (e) => toast.error(e instanceof Error ? e.message : "Couldn't rotate photo"),
                },
              )
            }
          >
            <RotateCw className={cn("size-5", rotate.isPending && "animate-spin")} />
          </button>
        )}
        <MoveToAlbum ids={[p.id]} current={p.album_id ?? null} />
        <a className={action} href={downloadUrl(p.id)} aria-label="Download the original">
          <Download className="size-5" />
        </a>
        <Link to="/files/$id" params={{ id: p.id }} className={action} aria-label="Open in Files" onClick={onClose}>
          <FolderOpen className="size-5" />
        </Link>
        <button
          className={action}
          aria-label="Delete"
          onClick={async () => {
            if (
              !(await confirmAction(`Delete “${p.title}”?`, {
                body: "You can restore it from Recent activity.",
                action: "Delete",
                destructive: true,
              }))
            )
              return
            remove.mutate({ id: p.id, type: "file" })
            if (photos.length <= 1) onClose()
            else if (index === photos.length - 1) onIndex(index - 1)
          }}
        >
          <Trash2 className="size-5" />
        </button>
      </div>
      <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden">
        {p.kind === "video" ? (
          <video key={p.id} src={contentUrl(p)} poster={thumbUrl(p)} controls autoPlay className="max-h-full max-w-full" />
        ) : (
          <div ref={zoom.ref} className="flex size-full touch-none items-center justify-center" {...zoom.handlers}>
            <img
              key={`${effective.id}:${effective.version ?? ""}`}
              src={zoom.scale > 1.5 && /\.(jpe?g|png|webp|gif|avif)$/i.test(p.title) ? contentUrl(effective) : previewUrl(effective)}
              alt={p.title}
              draggable={false}
              className={cn("max-h-full max-w-full object-contain select-none", zoom.zoomed ? "cursor-grab" : "cursor-zoom-in")}
              style={{
                transform: `translate(${zoom.x}px, ${zoom.y}px) scale(${zoom.scale})`,
                transition: zoom.moving ? "none" : "transform 0.15s ease-out",
              }}
            />
          </div>
        )}
        <button className={cn(action, "absolute left-2 max-md:hidden")} disabled={index === 0} onClick={() => go(-1)} aria-label="Previous">
          <ChevronLeft className="size-7" />
        </button>
        <button
          className={cn(action, "absolute right-2 max-md:hidden")}
          disabled={index >= photos.length - 1}
          onClick={() => go(1)}
          aria-label="Next"
        >
          <ChevronRight className="size-7" />
        </button>
      </div>
    </div>
  )
}

type Zoom = { s: number; x: number; y: number }

function useZoom(photo?: string) {
  const ref = useRef<HTMLDivElement>(null)
  const [z, setZ] = useState<Zoom>({ s: 1, x: 0, y: 0 })
  const [moving, setMoving] = useState(false)
  const gesture = useRef<{ d?: number; s: number; last?: { x: number; y: number }; tap?: number; wheel?: number }>({ s: 1 })
  useEffect(() => setZ({ s: 1, x: 0, y: 0 }), [photo])
  const at = (e: { clientX: number; clientY: number }) => {
    const r = ref.current!.getBoundingClientRect()
    return { x: e.clientX - r.left - r.width / 2, y: e.clientY - r.top - r.height / 2 }
  }
  const zoomTo = (s: number, c: { x: number; y: number }) =>
    setZ((o) => {
      const n = Math.min(5, Math.max(1, s))
      if (n === 1) return { s: 1, x: 0, y: 0 }
      const k = n / o.s
      return { s: n, x: c.x - (c.x - o.x) * k, y: c.y - (c.y - o.y) * k }
    })
  const toggle = (c: { x: number; y: number }) => (z.s > 1 ? setZ({ s: 1, x: 0, y: 0 }) : zoomTo(2.5, c))
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const wheel = (e: WheelEvent) => {
      e.preventDefault()
      setMoving(true)
      window.clearTimeout(gesture.current.wheel)
      gesture.current.wheel = window.setTimeout(() => setMoving(false), 150)
      setZ((o) => {
        const c = at(e)
        const n = Math.min(5, Math.max(1, o.s * Math.exp(-e.deltaY * 0.002)))
        if (n === 1) return { s: 1, x: 0, y: 0 }
        const k = n / o.s
        return { s: n, x: c.x - (c.x - o.x) * k, y: c.y - (c.y - o.y) * k }
      })
    }
    el.addEventListener("wheel", wheel, { passive: false })
    return () => el.removeEventListener("wheel", wheel)
  })
  const span = (t: React.TouchList) => Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY)
  const mid = (t: React.TouchList) => at({ clientX: (t[0].clientX + t[1].clientX) / 2, clientY: (t[0].clientY + t[1].clientY) / 2 })
  const handlers = {
    onDoubleClick: (e: React.MouseEvent) => toggle(at(e)),
    onTouchStart: (e: React.TouchEvent) => {
      setMoving(true)
      const g = gesture.current
      if (e.touches.length === 2) {
        g.d = span(e.touches)
        g.s = z.s
      } else if (e.touches.length === 1) {
        g.last = { x: e.touches[0].clientX, y: e.touches[0].clientY }
        const now = Date.now()
        if (g.tap && now - g.tap < 300) {
          toggle(at(e.touches[0]))
          g.tap = undefined
        } else g.tap = now
      }
    },
    onTouchMove: (e: React.TouchEvent) => {
      const g = gesture.current
      if (e.touches.length === 2 && g.d) zoomTo((g.s * span(e.touches)) / g.d, mid(e.touches))
      else if (e.touches.length === 1 && g.last && z.s > 1) {
        const t = e.touches[0]
        const dx = t.clientX - g.last.x
        const dy = t.clientY - g.last.y
        g.last = { x: t.clientX, y: t.clientY }
        setZ((o) => ({ ...o, x: o.x + dx, y: o.y + dy }))
      }
    },
    onTouchEnd: (e: React.TouchEvent) => {
      if (e.touches.length < 2) gesture.current.d = undefined
      if (e.touches.length === 0) setMoving(false)
    },
    onMouseDown: (e: React.MouseEvent) => {
      if (z.s === 1 || e.button !== 0) return
      setMoving(true)
      gesture.current.last = { x: e.clientX, y: e.clientY }
    },
    onMouseMove: (e: React.MouseEvent) => {
      const last = gesture.current.last
      if (!moving || !last || !(e.buttons & 1)) return
      gesture.current.last = { x: e.clientX, y: e.clientY }
      setZ((o) => ({ ...o, x: o.x + e.clientX - last.x, y: o.y + e.clientY - last.y }))
    },
    onMouseUp: () => setMoving(false),
    onMouseLeave: () => setMoving(false),
  }
  return { ref, handlers, scale: z.s, x: z.x, y: z.y, zoomed: z.s > 1, moving }
}
