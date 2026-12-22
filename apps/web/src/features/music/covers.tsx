import { Disc3, ListMusic } from "lucide-react"
import type { MusicCover } from "@/api/schema"
import { usePicture } from "@/lib/picture"
import { cn } from "@/lib/utils"
import { coverOf } from "./songs"

function colourOf(name: string) {
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return `var(--chart-${(h % 5) + 1})`
}

const edge = "outline-1 -outline-offset-1 outline-black/10 dark:outline-white/10"

export function Cover({ src, name, className, round }: { src?: string; name: string; className?: string; round?: boolean }) {
  const picture = usePicture(src)
  const shape = round ? "rounded-full" : "rounded-xl"
  if (picture.src)
    return <img {...picture} alt="" loading="lazy" className={cn("aspect-square w-full object-cover", edge, shape, className)} />
  const color = colourOf(name)
  return (
    <div
      className={cn("flex aspect-square w-full items-center justify-center", shape, className)}
      style={{ backgroundColor: `color-mix(in oklab, ${color} 18%, var(--muted))`, color }}
    >
      <Disc3 className="size-1/4 opacity-70" />
    </div>
  )
}

export function PlaylistCover({ name, covers = [], className }: { name: string; covers?: MusicCover[]; className?: string }) {
  const color = colourOf(name)
  const pictures = covers.flatMap((c) => coverOf(c) ?? [])
  if (pictures.length === 0)
    return (
      <div
        className={cn("flex aspect-square w-full items-center justify-center rounded-xl", className)}
        style={{ backgroundColor: `color-mix(in oklab, ${color} 18%, var(--muted))`, color }}
      >
        <ListMusic className="size-1/4 opacity-70" />
      </div>
    )
  const shown = pictures.length >= 4 ? pictures.slice(0, 4) : pictures.slice(0, 1)
  return (
    <div className={cn("grid aspect-square w-full overflow-hidden rounded-xl", edge, shown.length > 1 && "grid-cols-2", className)}>
      {shown.map((src) => (
        <img key={src} src={src} alt="" loading="lazy" className="aspect-square size-full object-cover" />
      ))}
    </div>
  )
}
