import { goTo, readTo } from "@/features/library/article-text"

const flingsFor = 600

const explored = () => document.documentElement.classList.contains("explored")

export function keepPlace(copy: HTMLElement, onRead: (percent: number, moved: boolean) => void) {
  let top = 0
  let width = innerWidth
  let percent = 0
  let moved = false
  let own = false
  let touching = false
  let byHand = false
  let rest = 0
  let waiting = 0
  let hold: (() => void) | undefined

  const settle = () => {
    hold?.()
    top = scrollY
  }
  const holdAt = (go: (() => void) | undefined) => {
    hold = go
    settle()
  }
  const backTo = (at: number) => holdAt(at > 0 && at < 100 ? () => goTo(window, copy, at) : undefined)
  const report = () => {
    waiting = 0
    percent = readTo(window, copy)
    onRead(percent, moved)
    moved = false
  }
  const onScroll = () => {
    if (scrollY !== top && (byHand || explored())) {
      hold = undefined
      moved = true
      own = true
    }
    if (byHand && !touching) letGo()
    top = scrollY
    waiting ||= requestAnimationFrame(report)
  }
  const touch = () => {
    touching = true
    byHand = true
    hold = undefined
    clearTimeout(rest)
  }
  const letGo = () => {
    touching = false
    clearTimeout(rest)
    rest = window.setTimeout(() => (byHand = false), flingsFor)
  }
  const press = () => {
    touch()
    letGo()
  }
  const onResize = () => {
    if (innerWidth === width) return
    width = innerWidth
    backTo(percent)
  }
  const layout = new ResizeObserver(settle)
  const heard: [string, () => void][] = [
    ["scroll", onScroll],
    ["touchstart", touch],
    ["touchend", letGo],
    ["touchcancel", letGo],
    ["wheel", press],
    ["keydown", press],
    ["resize", onResize],
  ]

  return {
    holdAt(go: () => void) {
      own = true
      holdAt(go)
    },
    backTo,
    stay: () => void (own = true),
    readElsewhere(to: number) {
      if (!own) backTo(to)
    },
    percent: () => percent,
    start() {
      for (const [name, hear] of heard) addEventListener(name, hear, { passive: true })
      layout.observe(document.body)
      report()
    },
    close() {
      for (const [name, hear] of heard) removeEventListener(name, hear)
      clearTimeout(rest)
      layout.disconnect()
      cancelAnimationFrame(waiting)
    },
  }
}
