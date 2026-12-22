import { Images } from "lucide-react"
import type { PhotoItem } from "@/api/schema"
import { thumbUrl } from "@/features/files/api"
import { usePicture } from "@/lib/picture"
import { cn } from "@/lib/utils"

export function Thumb({ photo, className }: { photo: PhotoItem; className: string }) {
  const picture = usePicture(photo.thumb ? thumbUrl(photo) : undefined)
  if (picture.src) return <img {...picture} alt="" loading="lazy" className={className} />
  return (
    <span className={cn("flex items-center justify-center bg-muted text-muted-foreground", className)}>
      <Images className="size-6 opacity-50" />
    </span>
  )
}
