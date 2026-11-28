import { cn } from "@/lib/utils"

/** Arza's seal: the mark, where you speak to Arza, and how you say yes. Plain is the flat one that sits beside the name. */
export function Seal({ className, plain }: { className?: string; plain?: boolean }) {
  return (
    <svg viewBox="0 0 64 64" className={cn("shrink-0", className)} aria-hidden="true">
      <circle cx="32" cy="32" r={plain ? 32 : 31} fill="var(--seal)" />
      {!plain && <circle cx="32" cy="32" r="26.5" fill="none" stroke="var(--seal-gold)" strokeWidth="1.5" />}
      <path
        d="M45 12.5 13 34.5Q9.5 37.5 14 38H56M24 9 37 55"
        transform={plain ? "translate(3.62 4.48) scale(.86)" : "translate(6.26 7.04) scale(.78)"}
        fill="none"
        stroke="var(--seal-gold)"
        strokeWidth={plain ? 8.5 : 7.5}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}
