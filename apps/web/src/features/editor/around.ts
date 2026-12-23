import { type EditorState, Facet } from "@codemirror/state"

export type Linked = { title: string; kind: string } | null

type Linkable = { id: string; title: string; kind: string }

export type Around = {
  find: (words: string) => Promise<Linkable[]>
  look: (id: string) => Promise<Linked | undefined>
  picture: (id: string) => string
  outside: (address: string) => string
  copy: (words: string) => void
  openEntity: (id: string) => void
  openWeb: (address: string) => void
  say: (problem: string) => void
}

const nothing: Around = {
  find: async () => [],
  look: async () => undefined,
  picture: () => "",
  outside: (address) => address,
  copy: () => {},
  openEntity: () => {},
  openWeb: () => {},
  say: () => {},
}

export const around = Facet.define<Around, Around>({ combine: ([given]) => given ?? nothing })

export const aroundOf = (state: EditorState) => state.facet(around)
