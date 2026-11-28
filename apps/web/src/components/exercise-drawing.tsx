import { drawingOf } from "@/features/training/drawings"
import { cn } from "@/lib/utils"

/** The exercise drawn (start, middle and end), tinted to the theme: the first position still, or the three in turn
 * when `animate` (still when the person asks for less motion). Nothing for an exercise without a drawing. */
export function ExerciseDrawing({
  id,
  name,
  animate = false,
  className,
}: {
  id?: string
  name: string
  animate?: boolean
  className?: string
}) {
  const slug = drawingOf(id)
  if (!slug) return null
  const frame = (n: number) => {
    const url = `url(/exercises/${slug}/${n}.svg)`
    return {
      maskImage: url,
      WebkitMaskImage: url,
      maskSize: "contain",
      WebkitMaskSize: "contain",
      maskRepeat: "no-repeat",
      WebkitMaskRepeat: "no-repeat",
      maskPosition: "center",
      WebkitMaskPosition: "center",
    }
  }
  return (
    <span
      role="img"
      aria-label={name}
      className={cn("relative block aspect-square shrink-0 text-foreground/80", animate && "ex-frames", className)}
    >
      {(animate ? [1, 2, 3] : [1]).map((n) => (
        <span key={n} className="absolute inset-[6%] bg-current" style={frame(n)} />
      ))}
    </span>
  )
}
