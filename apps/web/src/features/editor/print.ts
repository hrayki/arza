import { EditorView, ViewPlugin } from "@codemirror/view"

type Drawing = EditorView & { viewState: { printing: boolean }; measure: () => void }

const picturesWithin = 5000

function drawAll(view: EditorView) {
  const drawing = view as Drawing
  drawing.viewState.printing = true
  drawing.measure()
}

export const printsWhole = ViewPlugin.define((view) => {
  const before = () => drawAll(view)
  const after = () => {
    ;(view as Drawing).viewState.printing = false
    view.requestMeasure()
  }
  window.addEventListener("beforeprint", before)
  window.addEventListener("afterprint", after)
  return {
    destroy() {
      window.removeEventListener("beforeprint", before)
      window.removeEventListener("afterprint", after)
    },
  }
})

export async function print(view: EditorView) {
  drawAll(view)
  const pictures = Promise.allSettled([...view.dom.querySelectorAll("img")].map((img) => img.decode()))
  await Promise.race([pictures, new Promise((go) => setTimeout(go, picturesWithin))])
  window.print()
}
