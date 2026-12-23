import { type Annotation, Prec, Transaction } from "@codemirror/state"
import { EditorView } from "@codemirror/view"
import type { Around } from "@/features/editor/around"
import type { Attached, Progress } from "@/features/editor/attach"
import { externalUpdate } from "@/features/editor/extensions"
import { difference, openEditor } from "@/features/editor/open-editor"
import { Agreed, type Told } from "./agreed"
import { tell } from "./bridge"
import { el } from "./dom"
import type { FromApp, Opening } from "./messages"
import { mayStyle } from "./ready"

const whole = (words: string) => words.replace(/\r\n?/g, "\n")

const fromElsewhere: Annotation<unknown>[] = [externalUpdate.of(true), Transaction.addToHistory.of(false)]

type Sending = { resolve: (attached: Attached) => void; tell: (now: Progress) => void }

export function openWords(
  { doc, title: named, body, revision, article, place: left }: Opening,
  { around, placeholder, look, onBody }: { around: Around; placeholder: string; look: "page" | "box"; onBody: (body: string) => void },
) {
  const agreed = new Agreed(revision)
  const field = el("textarea", "title")
  const place = el("div", `words ${look}`)
  const sending = new Map<string, Sending>()
  const keys = new WeakMap<File, string>()
  const say = (told: Told, words: { title?: string; body?: string }) => tell({ is: "typed", doc, ...told, ...words })
  let on: "title" | "body" | "nothing" = "nothing"
  let hasCaret = left !== undefined && left.from + left.to > 0

  const editor = openEditor({
    parent: place,
    text: body,
    placeholder,
    around,
    onChange(update) {
      const words = update.state.doc.toString()
      say(agreed.typed(update.changes, update.startState.doc), { body: words })
      if (update.transactions.some((tr) => tr.isUserEvent("input.tick"))) tell({ is: "ticked" })
      onBody(words)
      writing()
    },
    upload: (file, report) =>
      new Promise((resolve) => {
        const key = keys.get(file) ?? ""
        const again = sending.has(key)
        sending.set(key, { resolve, tell: report })
        if (again) tell({ is: "again", doc, key })
      }),
    onLate: () => {},
    onLeave(file) {
      const key = keys.get(file) ?? ""
      sending.delete(key)
      tell({ is: "leave out", doc, key })
    },
    more: [
      mayStyle,
      Prec.highest(
        EditorView.domEventHandlers({
          focus: () => attend("body"),
          blur: () => attend("nothing"),
          paste(event) {
            if (!event.clipboardData?.files.length || event.clipboardData.types.includes("text/plain")) return false
            event.preventDefault()
            tell({ is: "paste", doc })
            return true
          },
        }),
      ),
    ],
  })

  function writing() {
    tell({ is: "writing", doc, on, ...editor.can() })
  }

  function attend(to: typeof on) {
    on = to
    hasCaret ||= to === "body"
    writing()
  }

  function onward() {
    if (article) return field.blur()
    editor.view.focus()
    editor.view.dispatch({ selection: { anchor: 0 } })
  }

  const fit = () => {
    field.style.height = "auto"
    field.style.height = `${field.scrollHeight}px`
  }
  field.rows = 1
  field.value = named
  field.placeholder = "Untitled"
  field.setAttribute("aria-label", "Title")
  field.enterKeyHint = article ? "done" : "go"
  field.autocapitalize = "sentences"
  field.addEventListener("focus", () => attend("title"))
  field.addEventListener("blur", () => attend("nothing"))
  field.addEventListener("input", (event) => {
    if (/\n/.test(field.value)) {
      const pasted = event instanceof InputEvent && event.inputType.startsWith("insertFrom")
      const at = field.selectionStart
      field.value = pasted ? field.value.replace(/\s*\n\s*/g, " ").trim() : field.value.replace(/\n/g, "")
      field.setSelectionRange(at, at)
      if (!pasted) onward()
    }
    fit()
    say(agreed.titled(), { title: field.value })
  })
  field.addEventListener("keydown", (event) => {
    if (event.key !== "Enter" || event.isComposing) return
    event.preventDefault()
    onward()
  })
  new ResizeObserver(fit).observe(place)

  const words = () => editor.view.state.doc.toString()

  return {
    field,
    place,
    editor,
    fit,
    words,
    heard: (seq: number) => agreed.heard(seq),
    replace({ title, body, revision, after }: Extract<FromApp, { is: "words" }>) {
      const shown = editor.view.state.doc
      const { changes, again, title: whose } = agreed.replaced(whole(body), revision, after, shown)
      if (!changes.empty) editor.view.dispatch({ changes, annotations: fromElsewhere })
      if (whose === "theirs") field.value = title
      else say(whose, { title: field.value })
      if (again) say(again, { body: words() })
      fit()
      onBody(words())
    },
    rewrite: (body: string) => editor.view.dispatch({ changes: difference(words(), body), userEvent: "input" }),
    attach(files: { key: string; name: string }[]) {
      const made = files
        .filter(({ key }) => !sending.has(key))
        .map(({ key, name }) => {
          const file = new File([], name)
          keys.set(file, key)
          return file
        })
      if (hasCaret) editor.attach(made)
      else editor.attachAtTheEnd(made)
    },
    sent: (key: string, fraction: number) => sending.get(key)?.tell({ sent: fraction }),
    attached(key: string, attached: Attached) {
      sending.get(key)?.resolve(attached)
      sending.delete(key)
    },
    failed: (key: string, why: string) => sending.get(key)?.tell({ sent: 0, why }),
    close: () => editor.view.destroy(),
  }
}
