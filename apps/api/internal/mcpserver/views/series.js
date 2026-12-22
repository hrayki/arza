const series = {
  asked: "",
  behind: false,
  view: null,
  order: [],
  original: [],
  failed: "",
  saving: false,
  note: { text: "", tone: "" },
  drag: null,
}

const root = h("main", { class: "frame series", tabindex: "-1" })
const touch = window.matchMedia("(pointer: coarse)")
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

async function readSeries(id) {
  const view = members(await host.callTool("series_members", { id }))
  while (view.next_offset) {
    const page = members(await host.callTool("series_members", { id, offset: view.next_offset }))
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

function editing() {
  return Boolean(series.drag || series.saving || (series.view && dirty()))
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
  if (series.drag || event.button > 0) return
  event.preventDefault()
  const handle = event.currentTarget
  series.drag = { m, row: handle.closest(".row"), handle, pointerId: event.pointerId, y: event.clientY, moved: false, frame: 0 }
  series.drag.row.classList.add("dragging")
  handle.focus({ preventScroll: true })
  handle.setPointerCapture(event.pointerId)
  handle.addEventListener("pointermove", onDrag)
  handle.addEventListener("pointerup", endDrag)
  handle.addEventListener("pointercancel", endDrag)
  handle.addEventListener("lostpointercapture", endDrag)
  series.drag.frame = requestAnimationFrame(scrollAlong)
}

function onDrag(event) {
  const d = series.drag
  if (!d || event.pointerId !== d.pointerId) return
  event.preventDefault()
  d.y = event.clientY
  place(d)
}

function scrollAlong() {
  const d = series.drag
  if (!d) return
  const box = scroller().getBoundingClientRect()
  const past = d.y < box.top + 32 ? d.y - box.top - 32 : d.y > box.bottom - 32 ? d.y - box.bottom + 32 : 0
  if (past) {
    const before = scroller().scrollTop
    scroller().scrollTop += Math.max(-14, Math.min(14, past / 3))
    if (scroller().scrollTop !== before) place(d)
  }
  d.frame = requestAnimationFrame(scrollAlong)
}

function scroller() {
  return root.querySelector(".body")
}

function place(d) {
  const from = series.order.indexOf(d.m)
  let to = from
  series.order.forEach((other, i) => {
    if (i === from) return
    const box = rowOf(other.id).getBoundingClientRect()
    const middle = box.top + box.height / 2
    if (i < from && d.y < middle) to = Math.min(to, i)
    if (i > from && d.y > middle) to = Math.max(to, i)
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
  series.drag = null
  cancelAnimationFrame(d.frame)
  if (d.moved) {
    series.note = { text: "", tone: "" }
    announce(d.m)
  }
  draw()
  catchUp()
}

function memberRow(m) {
  const title = str(m.title) || "Untitled"
  const meta = [str(m.year === 0 ? "" : m.year), str(m.by)].filter(Boolean).join(" · ")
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
        off: series.saving,
        onpointerdown: (e) => startDrag(e, m),
        onkeydown: (e) => onKey(e, m),
      }),
    h("span", { class: "num", "aria-hidden": "true", text: String(series.order.indexOf(m) + 1) }),
    cover(m.cover, title, series.view && series.view.kind),
    h("span", { class: "info" }, h("span", { class: "title", text: title }), meta && h("span", { class: "meta", text: meta })),
    canEdit()
      ? h("input", {
          class: "label",
          type: "text",
          value: m.label,
          maxLength: 40,
          placeholder: "Label",
          "aria-label": `Label for “${title}”`,
          "data-key": `l:${m.id}`,
          readOnly: series.saving,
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
  const text =
    series.note.text ||
    (series.saving
      ? "Saving…"
      : changed && series.behind
        ? "Your AI opened or changed a series meanwhile. Save your changes, or undo them to see it."
        : changed
          ? "Unsaved changes."
          : touch.matches
            ? "Drag ⠿ to reorder."
            : "Drag ⠿ or use the arrow keys to reorder.")
  return [
    h("p", { class: `note ${series.note.tone}`, role: series.note.tone === "error" ? "alert" : "status", text }),
    h("button", {
      class: "quiet",
      type: "button",
      text: "Undo changes",
      "data-key": "undo",
      off: !changed || series.saving,
      onclick: undo,
    }),
    h("button", {
      class: "primary",
      type: "button",
      text: series.saving ? "Saving…" : "Save order",
      "data-key": "save",
      off: !changed || series.saving,
      onclick: save,
    }),
  ]
}

function drawFoot() {
  if (foot) redraw(root, () => foot.replaceChildren(...footContent()))
}

function draw() {
  redraw(root, () => {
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
  catchUp()
}

function catchUp() {
  if (series.behind && !editing()) void load()
}

async function load() {
  series.behind = false
  if (!series.asked) {
    series.failed = "No series was given."
    draw()
    return
  }
  let view = null
  let failed = ""
  try {
    view = await readSeries(series.asked)
  } catch (err) {
    failed = friendly(err, "this series can't be shown")
  }
  if (editing()) {
    series.behind = true
    return
  }
  series.failed = failed
  if (view) use(view)
  draw()
}

async function save() {
  const id = series.view.id
  series.saving = true
  series.note = { text: "", tone: "" }
  draw()
  try {
    const fresh = await readSeries(id)
    const known = new Set(series.original.map((o) => o.id))
    const now = new Set(fresh.members.map((m) => m.id))
    if (known.size !== now.size || [...now].some((member) => !known.has(member))) {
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
    await host.callTool("set_series", { id, items })
    use(await readSeries(id))
    series.note = { text: "Saved.", tone: "done" }
    if (series.asked === id) series.behind = false
    const lines = series.order.slice(0, 40).map((m, i) => `${i + 1}. ${str(m.title)}${m.label ? ` (${m.label})` : ""}`)
    host.tellModel(`The user reordered the series “${str(series.view.title)}” in Arza: ${lines.join("; ")}.`)
  } catch (err) {
    const why = friendly(err, "the order can't be saved").replace(/\.?$/, ".")
    series.note = { text: `Couldn't save. ${why} Your changes are still here.`, tone: "error" }
  } finally {
    series.saving = false
    draw()
    catchUp()
  }
}

host.on("ui/notifications/tool-input", (p) => {
  series.asked = str((p.arguments || {}).id)
})

host.on("ui/notifications/tool-result", (p) => {
  if (editing()) {
    series.behind = true
    drawFoot()
    return
  }
  if (p.isError) {
    series.failed = sentence(textOf(p) || "This series can't be shown.")
    draw()
    return
  }
  ready.then((ok) => ok && load())
})

host.on("ui/notifications/tool-cancelled", () => {
  if (editing()) return
  series.failed = "Opening the series was stopped."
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
