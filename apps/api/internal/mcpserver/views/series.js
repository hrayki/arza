const series = {
  id: "",
  view: null,
  order: [],
  original: [],
  failed: "",
  aiProblem: "",
  saving: false,
  note: { text: "", tone: "" },
  drag: null,
}

const root = h("main", { class: "frame series" })
const live = h("p", { class: "sr", role: "status", "aria-live": "assertive" })
document.body.append(root, live)
let list = null
let foot = null
let ready = null

function members(text) {
  const data = parseJSON(text)
  if (!data || typeof data !== "object" || !Array.isArray(data.members)) {
    throw new Error(unclear)
  }
  return data
}

async function readSeries() {
  const view = members(await host.callTool("series_members", { id: series.id }))
  while (view.next_offset) {
    const page = members(await host.callTool("series_members", { id: series.id, offset: view.next_offset }))
    const known = new Set(view.members.map((m) => m.id))
    view.members.push(...page.members.filter((m) => !known.has(m.id)))
    view.next_offset = page.next_offset
  }
  return view
}

function use(view) {
  series.view = view
  series.order = view.members.map((m) => ({ ...m, label: str(m.label) }))
  series.original = series.order.map((m) => ({ id: m.id, label: m.label, position: m.position }))
}

function dirty() {
  if (series.order.length !== series.original.length) return true
  return series.order.some((m, i) => m.id !== series.original[i].id || m.label.trim() !== series.original[i].label)
}

function canEdit() {
  return Boolean(series.view && series.view.can_edit)
}

function rowOf(id) {
  return list && list.querySelector(`[data-id="${CSS.escape(id)}"]`)
}

function renumber() {
  if (!list) return
  list.querySelectorAll(".row").forEach((row, i) => {
    const num = row.querySelector(".num")
    if (num) num.textContent = String(i + 1)
  })
}

function announce(m) {
  const at = series.order.indexOf(m) + 1
  live.textContent = `“${str(m.title)}” is now ${at} of ${series.order.length}.`
}

function moveTo(from, to) {
  if (to < 0 || to >= series.order.length || to === from) return false
  const [m] = series.order.splice(from, 1)
  series.order.splice(to, 0, m)
  return true
}

function onKey(event, m) {
  if (series.saving) return
  const from = series.order.indexOf(m)
  const last = series.order.length - 1
  const to = { ArrowUp: from - 1, ArrowDown: from + 1, Home: 0, End: last }[event.key]
  if (to === undefined) return
  event.preventDefault()
  if (moveTo(from, Math.max(0, Math.min(last, to)))) {
    series.note = { text: "", tone: "" }
    draw()
    announce(m)
  }
}

function startDrag(event, m) {
  if (series.saving || event.button > 0) return
  event.preventDefault()
  const row = rowOf(m.id)
  if (!row) return
  series.drag = { m, row, pointerId: event.pointerId, moved: false }
  row.classList.add("dragging")
  window.addEventListener("pointermove", onDrag)
  window.addEventListener("pointerup", endDrag)
  window.addEventListener("pointercancel", endDrag)
}

function onDrag(event) {
  const d = series.drag
  if (!d || event.pointerId !== d.pointerId) return
  event.preventDefault()
  const scroller = root.querySelector(".body")
  if (scroller) {
    const box = scroller.getBoundingClientRect()
    if (event.clientY < box.top + 32) scroller.scrollTop -= 12
    else if (event.clientY > box.bottom - 32) scroller.scrollTop += 12
  }
  const from = series.order.indexOf(d.m)
  let to = from
  series.order.forEach((other, i) => {
    if (i === from) return
    const el = rowOf(other.id)
    if (!el) return
    const box = el.getBoundingClientRect()
    const middle = box.top + box.height / 2
    if (i < from && event.clientY < middle) to = Math.min(to, i)
    if (i > from && event.clientY > middle) to = Math.max(to, i)
  })
  if (!moveTo(from, to)) return
  d.moved = true
  const at = series.order.indexOf(d.m)
  series.order.slice(0, at).forEach((other) => list.insertBefore(rowOf(other.id), d.row))
  series.order.slice(at + 1).forEach((other) => list.append(rowOf(other.id)))
  renumber()
}

function endDrag(event) {
  const d = series.drag
  if (!d || event.pointerId !== d.pointerId) return
  window.removeEventListener("pointermove", onDrag)
  window.removeEventListener("pointerup", endDrag)
  window.removeEventListener("pointercancel", endDrag)
  series.drag = null
  if (d.moved) {
    series.note = { text: "", tone: "" }
    announce(d.m)
  }
  draw()
}

function memberRow(m) {
  const title = str(m.title) || "Untitled"
  const meta = [str(m.year === 0 ? "" : m.year), str(m.by)].filter(Boolean).join(" · ")
  const edit = canEdit() && !series.saving
  return h(
    "li",
    { class: "row", "data-id": m.id },
    canEdit() &&
      h("button", {
        class: "handle",
        type: "button",
        text: "⠿",
        "aria-label": `Move “${title}”`,
        "aria-describedby": "how",
        "data-key": `h:${m.id}`,
        disabled: series.saving,
        onpointerdown: (e) => startDrag(e, m),
        onkeydown: (e) => onKey(e, m),
      }),
    h("span", { class: "num", "aria-hidden": "true", text: String(series.order.indexOf(m) + 1) }),
    cover(m.cover, title, series.view && series.view.kind),
    h("span", { class: "info" }, h("span", { class: "title", text: title }), meta && h("span", { class: "meta", text: meta })),
    edit
      ? h("input", {
          class: "label",
          type: "text",
          value: m.label,
          maxLength: 40,
          placeholder: "Label",
          "aria-label": `Label for “${title}”`,
          "data-key": `l:${m.id}`,
          oninput: (e) => {
            m.label = e.target.value
            series.note = { text: "", tone: "" }
            drawFoot()
          },
        })
      : m.label && h("span", { class: "label fixed", text: m.label }),
  )
}

function footContent() {
  if (!series.view) return []
  if (!canEdit()) return [h("p", { class: "note", text: readOnlyText("the order can't be saved") })]
  const changed = dirty()
  const text = series.note.text || (series.saving ? "Saving…" : changed ? "Unsaved changes." : "Drag ⠿ or use the arrow keys to reorder.")
  return [
    h("p", { class: `note ${series.note.tone}`, role: series.note.tone === "error" ? "alert" : "status", text }),
    h("button", {
      class: "quiet",
      type: "button",
      text: "Undo changes",
      "data-key": "undo",
      disabled: !changed || series.saving,
      onclick: undo,
    }),
    h("button", {
      class: "primary",
      type: "button",
      text: series.saving ? "Saving…" : "Save order",
      "data-key": "save",
      disabled: !changed || series.saving,
      onclick: save,
    }),
  ]
}

function drawFoot() {
  if (foot) keepFocus(foot, () => foot.replaceChildren(...footContent()))
}

function draw() {
  keepFocus(root, () => {
    const v = series.view
    const kind = v ? str(v.kind) : ""
    const head = h(
      "header",
      { class: "head" },
      h(
        "div",
        {},
        h("h1", { text: v ? str(v.title) || "Series" : "Series order" }),
        h("p", {
          text: v ? plural(series.order.length, kind) : series.failed ? "" : "Loading the series…",
        }),
      ),
    )
    const parts = [head]
    if (series.aiProblem)
      parts.push(h("p", { class: "banner", text: `The change your AI asked for didn't go through: ${series.aiProblem}` }))
    let body
    if (series.failed) body = h("p", { class: "empty note error", role: "alert", text: series.failed })
    else if (!v) body = h("p", { class: "empty", text: "Waiting for Arza…" })
    else if (!series.order.length) body = h("p", { class: "empty", text: "This series has no members yet." })
    else {
      list = h(
        "ol",
        { class: `members${canEdit() ? "" : " still"}`, "aria-label": `Order of ${str(v.title)}` },
        series.order.map(memberRow),
      )
      body = list
    }
    parts.push(
      h("p", { class: "sr", id: "how", text: "Press the up or down arrow to move, Home or End to send to the top or bottom." }),
      h("div", { class: "body" }, body),
    )
    foot = h("div", { class: "foot" }, ...footContent())
    if (v) parts.push(foot)
    root.replaceChildren(...parts)
  })
}

function undo() {
  const byId = new Map(series.order.map((m) => [m.id, m]))
  series.order = series.original.map((o) => ({ ...byId.get(o.id), label: o.label }))
  series.note = { text: "", tone: "" }
  draw()
}

async function load() {
  if (!series.id) {
    series.failed = "No series was given."
    draw()
    return
  }
  try {
    use(await readSeries())
    series.failed = ""
  } catch (err) {
    series.failed = friendly(err, "this series can't be shown")
  }
  draw()
}

async function save() {
  if (!dirty() || series.saving) return
  series.saving = true
  series.note = { text: "", tone: "" }
  draw()
  try {
    const fresh = await readSeries()
    const known = new Set(series.original.map((o) => o.id))
    const now = new Set(fresh.members.map((m) => m.id))
    if (known.size !== now.size || [...now].some((id) => !known.has(id))) {
      const mine = series.order.filter((m) => now.has(m.id))
      const added = fresh.members.filter((m) => !known.has(m.id)).map((m) => ({ ...m, label: str(m.label) }))
      series.view = { ...fresh }
      series.original = fresh.members.map((m) => ({ id: m.id, label: str(m.label), position: m.position }))
      series.order = [...mine, ...added]
      series.note = {
        text: "This series changed while you were ordering it. New members are at the end; check the order and save again.",
        tone: "error",
      }
      return
    }
    const sameOrder = series.order.every((m, i) => m.id === series.original[i].id)
    const items = series.order.map((m, i) => {
      const item = { id: m.id, label: m.label.trim() }
      if (sameOrder) item.position = series.original[i].position
      return item
    })
    await host.callTool("set_series", { id: series.id, items })
    use(await readSeries())
    series.note = { text: "Saved.", tone: "done" }
    const lines = series.order.slice(0, 40).map((m, i) => `${i + 1}. ${str(m.title)}${m.label ? ` (${m.label})` : ""}`)
    host.tellModel(`The user reordered the series “${str(series.view.title)}” in Arza: ${lines.join("; ")}.`)
  } catch (err) {
    const why = friendly(err, "the order can't be saved").replace(/\.?$/, ".")
    series.note = { text: `Couldn't save: ${why} Your changes are still here.`, tone: "error" }
  } finally {
    series.saving = false
    draw()
  }
}

host.on("ui/notifications/tool-input", (p) => {
  series.id = str((p.arguments || {}).id)
})

host.on("ui/notifications/tool-result", (p) => {
  series.aiProblem = p.isError ? textOf(p) || "unknown error" : ""
  ready.then((ok) => ok && load())
})

host.on("ui/notifications/tool-cancelled", () => {
  series.failed = "The change was stopped before it finished."
  draw()
})

draw()
ready = host.connect("Arza series order").then(
  () => true,
  (err) => {
    series.failed = err instanceof Error ? err.message : String(err)
    draw()
    return false
  },
)
