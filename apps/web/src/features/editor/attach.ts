import { type Extension, StateEffect, StateField } from "@codemirror/state"
import { Decoration, EditorView, WidgetType } from "@codemirror/view"
import { toast } from "sonner"

export type Attached = { id: string; title: string; picture: boolean }

export type AttachHooks = {
  upload: (file: File, onProgress: (fraction: number) => void) => Promise<Attached>
  onLate: (markdown: string) => void
}

type Sending = { id: number; at: number; file: File; sent: number; why?: string }

const begin = StateEffect.define<Sending>({ map: (value, changes) => ({ ...value, at: changes.mapPos(value.at, -1) }) })
const report = StateEffect.define<Pick<Sending, "id" | "sent" | "why">>()
const finish = StateEffect.define<number>()

const cameraName = /^(img|image|dsc|pxl|mvimg|screenshot|pasted|photo|vid)[\s_\-(\d]/i

function linkFor({ id, title, picture }: Attached) {
  const name = title.replace(/[[\]\n]/g, "").trim()
  const spoken = name.replace(/\.[a-z0-9]{1,5}$/i, "")
  return picture ? `![${cameraName.test(name) || /^image$/i.test(spoken) ? "" : spoken}](arza:${id})` : `[${name || "File"}](arza:${id})`
}

const percent = (fraction: number) => `${Math.round(fraction * 100)}%`

class SendingWidget extends WidgetType {
  constructor(
    readonly sending: Sending,
    readonly again: () => void,
    readonly leave: () => void,
  ) {
    super()
  }
  eq({ sending }: SendingWidget) {
    return sending.id === this.sending.id && sending.why === this.sending.why && percent(sending.sent) === percent(this.sending.sent)
  }
  toDOM() {
    const { file, sent, why } = this.sending
    const el = document.createElement("span")
    el.className = why ? "cm-sending cm-sending-failed" : "cm-sending"
    el.setAttribute("role", why ? "alert" : "status")
    const says = document.createElement("span")
    says.textContent = why ? `${file.name} wasn’t added: ${why}.` : `Adding ${file.name}… ${percent(sent)}`
    el.append(says)
    if (!why) return el
    for (const [label, run] of [
      ["Try again", this.again],
      ["Leave it out", this.leave],
    ] as const) {
      const button = document.createElement("button")
      button.type = "button"
      button.textContent = label
      button.addEventListener("mousedown", (e) => e.preventDefault())
      button.addEventListener("click", run)
      el.append(button)
    }
    return el
  }
}

export function attaching(hooks: AttachHooks) {
  let serial = 0
  let queue = Promise.resolve()

  const field = StateField.define<Sending[]>({
    create: () => [],
    update(value, tr) {
      if (tr.docChanged) {
        const placed = value.find((s) => tr.effects.some((e) => e.is(finish) && e.value === s.id))
        const comesAfter = (s: Sending) => placed !== undefined && s.at === placed.at && s.id > placed.id
        value = value.map((s) => ({ ...s, at: tr.changes.mapPos(s.at, comesAfter(s) ? 1 : -1) }))
      }
      for (const e of tr.effects) {
        if (e.is(begin)) value = [...value.filter((s) => s.id !== e.value.id), e.value]
        if (e.is(report)) value = value.map((s) => (s.id === e.value.id ? { ...s, ...e.value } : s))
        if (e.is(finish)) value = value.filter((s) => s.id !== e.value)
      }
      return value
    },
  })

  let shown: EditorView | undefined

  const place = (view: EditorView, id: number, attached: Attached) => {
    const at = view.state.field(field).find((s) => s.id === id)?.at ?? view.state.selection.main.head
    const line = view.state.doc.lineAt(at)
    const link = linkFor(attached)
    const [before, after] = [line.text.slice(0, at - line.from).trim(), line.text.slice(at - line.from).trim()]
    const alone = attached.picture && !after
    const here = view.state.selection.main.head === at
    const under = line.number > 1 && view.state.doc.line(line.number - 1).text.trim()
    const gap = !alone ? "" : before ? "\n\n" : under ? "\n" : ""
    const insert = `${gap}${link}${alone && here ? "\n\n" : ""}`
    view.dispatch({
      changes: { from: at, insert },
      selection: here ? { anchor: at + insert.length } : undefined,
      effects: finish.of(id),
      userEvent: "input.paste",
    })
  }

  const send = (view: EditorView, sending: Sending) => {
    const tell = (change: Pick<Sending, "sent" | "why">) => {
      if (view.dom.isConnected) view.dispatch({ effects: report.of({ id: sending.id, ...change }) })
    }
    queue = queue.then(async () => {
      try {
        const attached = await hooks.upload(sending.file, (sent) => tell({ sent, why: undefined }))
        if (view.dom.isConnected) place(view, sending.id, attached)
        else hooks.onLate(linkFor(attached))
      } catch (err) {
        const why = err instanceof Error && err.message ? err.message : "the upload failed"
        if (view.dom.isConnected) tell({ sent: 0, why })
        else toast.error(`${sending.file.name} wasn’t added to your note: ${why}`)
      }
    })
  }

  const widgets = EditorView.decorations.compute([field], (state) =>
    Decoration.set(
      state.field(field).map((sending) =>
        Decoration.widget({
          side: -1,
          widget: new SendingWidget(
            sending,
            () => {
              const view = shown
              const now = view?.state.field(field).find((s) => s.id === sending.id)
              if (!view || !now) return
              view.dispatch({ effects: report.of({ id: now.id, sent: 0, why: undefined }) })
              send(view, now)
            },
            () => shown?.dispatch({ effects: finish.of(sending.id) }),
          ),
        }).range(sending.at),
      ),
      true,
    ),
  )

  const attach = (view: EditorView, files: Iterable<File>, at = view.state.selection.main.head) => {
    shown = view
    for (const file of files) {
      const sending = { id: ++serial, at, file, sent: 0 }
      view.dispatch({ effects: begin.of(sending) })
      send(view, sending)
    }
  }

  const events = EditorView.domEventHandlers({
    paste(event, view) {
      const files = event.clipboardData?.files
      if (!files?.length || event.clipboardData?.types.includes("text/plain")) return false
      event.preventDefault()
      attach(view, files)
      return true
    },
    drop(event, view) {
      const files = event.dataTransfer?.files
      if (!files?.length) return false
      event.preventDefault()
      attach(view, files, view.posAtCoords({ x: event.clientX, y: event.clientY }) ?? view.state.doc.length)
      return true
    },
  })

  const extension: Extension = [field, widgets, events]
  return { extension, attach }
}
