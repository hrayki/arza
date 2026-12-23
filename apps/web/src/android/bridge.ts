import type { FromApp, ToApp } from "./messages"

type Port = { postMessage: (message: string) => void; onmessage: ((event: MessageEvent<string>) => void) | null }

declare global {
  interface Window {
    arzaApp?: Port
  }
}

export const tell = (message: ToApp) => window.arzaApp?.postMessage(JSON.stringify(message))

export function listen(hear: (message: FromApp) => void) {
  if (window.arzaApp) window.arzaApp.onmessage = ({ data }) => hear(JSON.parse(data) as FromApp)
}

let asked = 0
const waiting = new Map<number, (answer: Extract<FromApp, { ask: number }>) => void>()

export function ask<T>(question: { is: "find"; words: string } | { is: "look up"; id: string }, read: (answer: FromApp) => T): Promise<T> {
  const number = ++asked
  return new Promise((resolve) => {
    waiting.set(number, (answer) => resolve(read(answer)))
    tell({ ...question, ask: number })
  })
}

export function answered(answer: Extract<FromApp, { ask: number }>) {
  waiting.get(answer.ask)?.(answer)
  waiting.delete(answer.ask)
}
