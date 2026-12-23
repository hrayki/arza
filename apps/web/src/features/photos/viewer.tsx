import { Link } from "@tanstack/react-router"
import { ChevronLeft, ChevronRight, Download, FolderInput, FolderOpen, Heart, RotateCw, Trash2, X } from "lucide-react"
import { Dialog } from "radix-ui"
import { useEffect, useEffectEvent, useRef, useState, type ReactNode } from "react"
import { toast } from "sonner"
import type { PhotoItem } from "@/api/schema"
import { focusItself } from "@/components/ui/dialog"
import { BackToOpener } from "@/components/ui/opener"
import { contentUrl, downloadUrl, previewUrl, thumbUrl } from "@/features/files/api"
import { dayInWords, timeOf } from "@/lib/dates"
import { useLayer } from "@/lib/layers"
import { useRemove } from "@/lib/remove"
import { cn } from "@/lib/utils"
import { usePhotosMeta, useRotatePhoto, useTakenAt, useTogglePhotoFavourite } from "./api"
import { MoveToAlbum } from "./move-menu"
import { useZoom } from "./zoom"

const action =
  "flex size-11 shrink-0 items-center justify-center rounded-full text-white/85 hover:bg-white/15 hover:text-white disabled:opacity-40 [&_svg]:size-5"

export function PhotoViewer({
  photos,
  id,
  onShow,
  onClose,
}: {
  photos: PhotoItem[]
  id: string
  onShow: (photo: PhotoItem) => void
  onClose: () => void
}) {
  const index = usePlace(photos, id, onShow, onClose)
  const [gone, setGone] = useState<string>()
  const moveOn = useEffectEvent(() => {
    setGone(undefined)
    const next = photos[index + 1] ?? photos[index - 1]
    if (next) onShow(next)
    else onClose()
  })
  useEffect(() => {
    if (gone === id) moveOn()
  }, [gone, id])
  const { photo: p, favourite, ...acts } = usePhotoActs(photos[index], setGone)
  useLayer(true, onClose)
  const takenAt = useTakenAt()
  const touch = useRef<{ x: number; y: number } | null>(null)
  const zoom = useZoom(p?.id)
  const album = usePhotosMeta().data?.albums.find((a) => a.id === p?.album_id)?.title
  const go = (by: number) => {
    const next = photos[index + by]
    if (next) onShow(next)
  }
  useEffect(() => {
    for (const n of [photos[index + 1], photos[index - 1]]) if (n?.kind === "image") new Image().src = previewUrl(n)
  }, [index, photos])
  if (!p) return null
  const taken = takenAt(p)
  const buttons = (
    <>
      <button
        className={action}
        aria-pressed={p.favourite}
        {...named(p.favourite ? "Remove from favourites" : "Favourite")}
        onClick={favourite}
      >
        <Heart className={cn(p.favourite && "fill-current text-white")} />
      </button>
      <MoveToAlbum
        ids={[p.id]}
        current={p.album_id ?? null}
        trigger={
          <button className={action} {...named("Move to an album")}>
            <FolderInput />
          </button>
        }
      />
      {p.kind === "image" && (
        <button className={action} disabled={acts.turning} {...named("Turn it to the right")} onClick={acts.turn}>
          <RotateCw className={cn(acts.turning && "animate-spin")} />
        </button>
      )}
      <a className={action} href={downloadUrl(p.id)} {...named("Download")}>
        <Download />
      </a>
      <Link to="/files/$id" params={{ id: p.id }} className={action} {...named("Open in Files")}>
        <FolderOpen />
      </Link>
      <button className={action} {...named("Delete")} onClick={acts.remove}>
        <Trash2 />
      </button>
    </>
  )
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Content
          aria-describedby={undefined}
          onKeyDown={(e) => {
            if (e.ctrlKey || e.metaKey || e.altKey) return
            if (e.key === "ArrowLeft") go(-1)
            else if (e.key === "ArrowRight") go(1)
            else if (e.key === "f" || e.key === "F") favourite()
          }}
          onOpenAutoFocus={focusItself}
          onTouchStart={(e) =>
            (touch.current = e.touches.length === 1 && !zoom.zoomed ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null)
          }
          onTouchEnd={(e) => {
            if (!touch.current || zoom.zoomed) return
            const [dx, dy] = [e.changedTouches[0].clientX - touch.current.x, e.changedTouches[0].clientY - touch.current.y]
            touch.current = null
            if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) go(dx < 0 ? 1 : -1)
            else if (dy > 90 && dy > 2 * Math.abs(dx)) onClose()
          }}
          className="fixed inset-0 z-50 flex flex-col bg-black text-white outline-none"
        >
          <BackToOpener />
          <div className="flex shrink-0 items-center gap-1 px-2 py-1.5">
            <button className={action} {...named("Close")} onClick={onClose}>
              <X />
            </button>
            <div className="min-w-0 flex-1 px-1">
              <Dialog.Title className="truncate text-[15px] leading-5 font-medium">{dayInWords(taken)}</Dialog.Title>
              <p className="truncate text-[13px] leading-4.5 text-white/70 tabular-nums">
                {[timeOf(taken), album].filter(Boolean).join(" · ")}
              </p>
            </div>
            <div className="flex items-center max-md:hidden">{buttons}</div>
          </div>
          <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden">
            {p.kind === "video" ? (
              <video key={p.id} src={contentUrl(p)} poster={thumbUrl(p)} controls autoPlay playsInline className="max-h-full max-w-full" />
            ) : (
              <Zoomable zoom={zoom}>
                <img
                  key={`${p.id}:${p.version ?? ""}`}
                  src={zoom.scale > 1.5 && /\.(jpe?g|png|webp|gif|avif)$/i.test(p.title) ? contentUrl(p) : previewUrl(p)}
                  alt={p.title}
                  draggable={false}
                  className={cn("max-h-full max-w-full object-contain select-none", zoom.zoomed ? "cursor-grab" : "cursor-zoom-in")}
                  style={{
                    transform: `translate(${zoom.x}px, ${zoom.y}px) scale(${zoom.scale})`,
                    transition: zoom.moving ? "none" : "transform 0.15s ease-out",
                  }}
                />
              </Zoomable>
            )}
            <button
              className={cn(action, "absolute left-2 max-md:hidden")}
              disabled={index === 0}
              onClick={() => go(-1)}
              {...named("Previous")}
            >
              <ChevronLeft className="size-7!" />
            </button>
            <button
              className={cn(action, "absolute right-2 max-md:hidden")}
              disabled={index >= photos.length - 1}
              onClick={() => go(1)}
              {...named("Next")}
            >
              <ChevronRight className="size-7!" />
            </button>
          </div>
          <div className="flex shrink-0 items-center justify-between px-3 pt-1 pb-[max(0.5rem,env(safe-area-inset-bottom))] md:hidden">
            {buttons}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

function usePlace(photos: PhotoItem[], id: string, onShow: (photo: PhotoItem) => void, onClose: () => void) {
  const last = useRef<number>(undefined)
  const found = photos.findIndex((p) => p.id === id)
  if (found >= 0) last.current = found
  const place = last.current === undefined ? -1 : Math.min(last.current, photos.length - 1)
  const settle = useEffectEvent(() => {
    if (photos[place]) onShow(photos[place])
    else onClose()
  })
  const lost = found < 0
  useEffect(() => {
    if (lost) settle()
  }, [lost])
  return place
}

const named = (label: string) => ({ "aria-label": label, title: label })

function Zoomable({ zoom, children }: { zoom: ReturnType<typeof useZoom>; children: ReactNode }) {
  return (
    <div ref={zoom.ref} className="flex size-full touch-none items-center justify-center" {...zoom.handlers}>
      {children}
    </div>
  )
}

function usePhotoActs(kept: PhotoItem | undefined, gone: (id: string) => void) {
  const [changed, setChanged] = useState<Record<string, Partial<PhotoItem>>>({})
  const p = kept && { ...kept, ...changed[kept.id] }
  const change = (id: string, to: Partial<PhotoItem>) => setChanged((was) => ({ ...was, [id]: { ...was[id], ...to } }))
  const remove = useRemove()
  const mark = useTogglePhotoFavourite()
  const rotate = useRotatePhoto()
  return {
    photo: p,
    turning: rotate.isPending,
    favourite: () => {
      if (!p) return
      const { id, favourite: was = false } = p
      change(id, { favourite: !was })
      mark.mutate({ id, favourite: !was }, { onError: () => change(id, { favourite: was }) })
    },
    turn: () => {
      if (p)
        rotate.mutate(
          { id: p.id, degrees: 90 },
          {
            onSuccess: ({ version, width, height }) => change(p.id, { version, width, height }),
            onError: (e) => void toast.error(e.message || "Couldn't turn the photo"),
          },
        )
    },
    remove: () => {
      if (p) void remove({ ...p, type: "file" }, () => gone(p.id))
    },
  }
}
