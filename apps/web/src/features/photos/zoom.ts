import { useEffect, useRef, useState } from "react"

type Zoom = { s: number; x: number; y: number }

export function useZoom(photo?: string) {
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
