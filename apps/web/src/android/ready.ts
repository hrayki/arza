import { EditorView } from "@codemirror/view"
import type { Around } from "@/features/editor/around"
import { loadMaths } from "@/features/editor/maths"
import { openEditor } from "@/features/editor/open-editor"
import { el } from "./dom"

const longest = 400

export const mayStyle = EditorView.cspNonce.of(document.querySelector<HTMLMetaElement>("meta[name=styles]")?.nonce ?? "")

const faces = ["500 16px", "italic 400 16px"].flatMap((how) => [`${how} 'EB Garamond'`, `${how} 'Source Sans 3'`])

const loaded = Promise.allSettled(faces.map((face) => document.fonts.load(face)))

export const fontsReady = Promise.race([loaded, new Promise((resolve) => setTimeout(resolve, longest))])

const sample = `Words with **weight**, *lean*, \`code\` and a [link](https://example.org).

## Heading

- [x] Done
- [ ] To do

1. First

> Said

| One | Two |
| --- | --- |
| 1 | 2 |

\`\`\`js
const one = 1
\`\`\`
`

export async function rehearse(around: Around, busy: () => boolean) {
  await loaded
  if (busy()) return
  const stage = el("div", "stage")
  document.body.append(stage)
  const { view } = openEditor({
    parent: stage,
    text: sample,
    around,
    onChange: () => {},
    upload: () => Promise.reject(new Error("rehearsal")),
    onLate: () => {},
    onLeave: () => {},
    more: mayStyle,
  })
  view.requestMeasure()
  await new Promise((resolve) => setTimeout(resolve))
  view.destroy()
  stage.remove()
  await loadMaths()
}
