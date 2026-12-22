import { Disc3, ListMusic } from "lucide-react"
import { usePicture } from "@/lib/picture"
import { cn } from "@/lib/utils"

function colourOf(name: string) {
  let h = 0
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return `var(--chart-${(h % 5) + 1})`
}

export function Cover({ src, name, className, round }: { src?: string; name: string; className?: string; round?: boolean }) {
  const picture = usePicture(src)
  const shape = round ? "rounded-full" : "rounded-xl"
  if (picture.src)
    return (
      <img
        {...picture}
        alt=""
        loading="lazy"
        className={cn(
          "aspect-square w-full object-cover outline-1 -outline-offset-1 outline-black/10 dark:outline-white/10",
          shape,
          className,
        )}
      />
    )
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

export function PlaylistCover({ name }: { name: string }) {
  const color = colourOf(name)
  return (
    <div
      className="flex aspect-square w-full items-center justify-center rounded-xl"
      style={{
        background: `linear-gradient(135deg, color-mix(in oklab, ${color} 35%, var(--muted)), color-mix(in oklab, ${color} 12%, var(--muted)))`,
        color,
      }}
    >
      <ListMusic className="size-1/4" />
    </div>
  )
}
