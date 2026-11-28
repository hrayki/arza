import { useLayoutEffect, useRef, type ReactNode } from "react"

/** A sheet that rises over the page on a phone, to the top or only as tall as what it holds (fit). Its top edge is a
 * handle: pulled down past a third of a hand's width, or flicked, the sheet goes back down; what's inside scrolls as
 * usual, since only the handle drags. */
export function PhoneSheet({
  label,
  bar,
  children,
  onClose,
  fit,
}: {
  label: string
  bar: (close: () => void) => ReactNode
  children: ReactNode
  onClose: () => void
  fit?: boolean
}) {
  const sheet = useRef<HTMLElement>(null)
  const shade = useRef<HTMLDivElement>(null)
  const drag = useRef<{ y: number; at: number; lastY: number; lastAt: number; speed: number; moved: boolean } | null>(null)
  const dragged = useRef(false)
  const closing = useRef(false)

  // The sheet may be kept in the page while it's closed: each time it's shown again it starts from rest.
  useLayoutEffect(() => {
    closing.current = false
    for (const el of [sheet.current, shade.current]) el?.removeAttribute("style")
  }, [])

  const settle = (to: number, then?: () => void) => {
    const el = sheet.current
    if (!el) return then?.()
    el.style.transition = "transform 200ms cubic-bezier(0.32, 0.72, 0, 1)"
    el.style.transform = to ? `translateY(${to}px)` : "translateY(0)"
    if (shade.current) {
      shade.current.style.transition = "opacity 200ms"
      shade.current.style.opacity = to ? "0" : "1"
    }
    window.setTimeout(() => then?.(), 200)
  }

  const close = () => {
    if (closing.current) return
    closing.current = true
    settle(sheet.current?.offsetHeight ?? window.innerHeight, onClose)
  }

  return (
    <div className="fixed inset-0 z-50">
      <div ref={shade} className="absolute inset-0 animate-in bg-black/35 duration-200 fade-in" onClick={close} />
      <section
        ref={sheet}
        aria-label={label}
        className={
          "absolute inset-x-0 bottom-0 flex animate-in flex-col overflow-hidden rounded-t-2xl border-t bg-background shadow-lift duration-200 ease-out slide-in-from-bottom-6 " +
          (fit ? "max-h-[calc(100%-max(2.5rem,env(safe-area-inset-top)))]" : "top-[max(2.5rem,env(safe-area-inset-top))]")
        }
      >
        <div
          className="relative shrink-0 touch-none"
          onPointerDown={(e) => {
            if (closing.current || (e.pointerType === "mouse" && e.button !== 0)) return
            drag.current = { y: e.clientY, at: e.timeStamp, lastY: e.clientY, lastAt: e.timeStamp, speed: 0, moved: false }
            dragged.current = false
          }}
          onPointerMove={(e) => {
            const d = drag.current
            const el = sheet.current
            if (!d || !el) return
            const dy = Math.max(0, e.clientY - d.y)
            if (!d.moved && dy < 6) return
            if (!d.moved) {
              d.moved = true
              dragged.current = true
              e.currentTarget.setPointerCapture(e.pointerId)
              el.style.animation = "none"
              el.style.transition = "none"
              if (shade.current) {
                shade.current.style.animation = "none"
                shade.current.style.transition = "none"
              }
            }
            if (e.timeStamp > d.lastAt) d.speed = (e.clientY - d.lastY) / (e.timeStamp - d.lastAt)
            d.lastY = e.clientY
            d.lastAt = e.timeStamp
            el.style.transform = `translateY(${dy}px)`
            if (shade.current) shade.current.style.opacity = String(Math.max(0, 1 - dy / el.offsetHeight))
          }}
          onPointerUp={(e) => {
            const d = drag.current
            drag.current = null
            if (!d?.moved) return
            const dy = Math.max(0, e.clientY - d.y)
            if (dy > 110 || (dy > 24 && d.speed > 0.5)) close()
            else settle(0)
          }}
          onPointerCancel={() => {
            if (drag.current?.moved) settle(0)
            drag.current = null
          }}
          onClickCapture={(e) => {
            if (!dragged.current) return
            dragged.current = false
            e.stopPropagation()
            e.preventDefault()
          }}
        >
          <span className="pointer-events-none absolute top-1.5 left-1/2 h-1 w-9 -translate-x-1/2 rounded-full bg-rule-2" />
          {bar(close)}
        </div>
        {children}
      </section>
    </div>
  )
}
