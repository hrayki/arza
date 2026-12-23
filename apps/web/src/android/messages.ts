import type { Insertion } from "@/features/editor/insert"

type Place = { top: number; from: number; to: number }

export type LinkRow = { id: string; title: string; about: string; icon: string; color: string; own: boolean }

type Next = { id: string; title: string; length: string }

export type ArticleLook = { size: number; width: number }

export type Article = {
  html?: string
  why?: string
  overview?: string
  site?: string
  hasPage: boolean
  readTo: number
  quote?: number
  look: ArticleLook
}

export type Opening = {
  doc: number
  title: string
  body: string
  revision: number
  place?: Place
  focus?: "title" | "body"
  article?: Article
}

export type About = {
  doc: number
  folders: { id: string; title: string }[]
  marks: { icon: string; says: string }[]
  facts: string
  over: boolean
  next?: Next
  linked: LinkRow[]
  mentions: LinkRow[]
}

export type Look = { dark: boolean; scale: number; titleScale: number; below: number; wide: boolean; explored: boolean }

export type FromApp =
  | ({ is: "look" } & Look)
  | ({ is: "open" } & Opening)
  | { is: "close"; doc: number }
  | { is: "words"; doc: number; title: string; body: string; revision: number; after: number }
  | { is: "heard"; doc: number; seq: number }
  | ({ is: "about" } & About)
  | { is: "insert"; doc: number; what: Insertion }
  | { is: "undo" | "redo" | "rest" | "highlight"; doc: number }
  | { is: "focus"; doc: number; on: "title" | "body" }
  | { is: "attach"; doc: number; files: { key: string; name: string }[] }
  | { is: "sent"; doc: number; key: string; fraction: number }
  | { is: "attached"; doc: number; key: string; id: string; title: string; picture: boolean }
  | { is: "failed"; doc: number; key: string; why: string }
  | { is: "found"; ask: number; items: { id: string; title: string; kind: string }[] }
  | { is: "looked"; ask: number; known: boolean; item?: { title: string; kind: string } }
  | { is: "article"; doc: number; look: ArticleLook }
  | { is: "copy"; doc: number; article: Article }
  | { is: "go"; doc: number; to: number }

export type ToApp =
  | { is: "ready" }
  | { is: "drawn" | "broken" | "closed"; doc: number }
  | { is: "typed"; doc: number; seq: number; revision: number; title?: string; body?: string }
  | ({ is: "place"; doc: number } & Place)
  | { is: "writing"; doc: number; on: "title" | "body" | "nothing"; undo: boolean; redo: boolean }
  | { is: "find"; ask: number; words: string }
  | { is: "look up"; ask: number; id: string }
  | { is: "open item" | "open folder" | "next"; id: string }
  | { is: "open address"; address: string }
  | { is: "copy"; words: string }
  | { is: "say"; problem: string }
  | { is: "ticked" }
  | { is: "again" | "leave out"; doc: number; key: string }
  | { is: "paste" | "link" | "finish" | "original" | "highlighted"; doc: number }
  | { is: "unlink"; doc: number; id: string }
  | { is: "choosing"; doc: number; words: boolean }
  | { is: "read"; doc: number; percent: number; moved: boolean }
