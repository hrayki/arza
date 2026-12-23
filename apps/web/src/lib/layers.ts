import { createBrowserHistory, type RouterHistory } from "@tanstack/react-router"
import { useEffectEvent, useLayoutEffect } from "react"

declare module "@tanstack/react-router" {
  interface HistoryState {
    layers?: number
  }
}

type Layer = { close: () => void }

const longestWait = 500

let layers: Layer[] = []
let addStep: RouterHistory["push"] | undefined
let history: RouterHistory | undefined
let waiting: (() => void)[] = []
let leaving: number | undefined
let settling: number | undefined

const steps = () => history?.location.state.layers ?? 0

function takeBack(many: number) {
  if (!history) return
  history.flush()
  leaving = window.setTimeout(arrived, longestWait)
  history.go(-many)
}

function arrived() {
  window.clearTimeout(leaving)
  leaving = undefined
  const then = waiting
  waiting = []
  for (const go of then) go()
  settleSoon()
}

function settle() {
  settling = undefined
  if (!history || leaving !== undefined) return
  const extra = steps() - layers.length
  if (extra > 0) return takeBack(extra)
  for (let n = steps() + 1; n <= layers.length; n++) {
    addStep?.(history.location.href, { ...history.location.state, layers: n })
    history.flush()
  }
}

function settleSoon() {
  settling ??= window.setTimeout(settle)
}

function fromThePage(go: () => void) {
  if (leaving === undefined && steps() === 0) return go()
  waiting.push(go)
  if (leaving === undefined) takeBack(steps())
}

export function layeredHistory(): RouterHistory {
  const own = createBrowserHistory()
  const { push, replace } = own
  own.push = (path, state, options) => fromThePage(() => push(path, state, options))
  own.replace = (path, state, options) => fromThePage(() => replace(path, state, options))
  own.subscribe(({ action: { type } }) => {
    if (type === "PUSH" || type === "REPLACE") return
    if (leaving !== undefined) {
      queueMicrotask(arrived)
      return
    }
    for (const layer of layers.slice(steps()).reverse()) layer.close()
    settleSoon()
  })
  addStep = push
  history = own
  settleSoon()
  return own
}

function open(close: () => void) {
  const layer = { close }
  layers = [...layers, layer]
  settleSoon()
  return () => {
    layers = layers.filter((l) => l !== layer)
    settleSoon()
  }
}

export function useLayer(isOpen: boolean, close: () => void) {
  const latest = useEffectEvent(close)
  useLayoutEffect(() => {
    if (isOpen) return open(() => latest())
  }, [isOpen])
}
