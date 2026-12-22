const picker = {
  kind: "",
  query: "",
  results: null,
  failed: "",
  kept: {},
  canAdd: undefined,
  chosen: new Set(),
  status: "want",
  layout: window.innerWidth < 420 ? "list" : "grid",
  adding: false,
  problems: {},
  note: { text: "", tone: "" },
}

const root = h("main", { class: "frame picker", tabindex: "-1" })
document.body.append(root)

function pickerKind() {
  return picker.kind || (picker.results && picker.results[0] && str(picker.results[0].kind)) || ""
}

function toggle(id) {
  if (picker.adding) return
  if (picker.chosen.has(id)) picker.chosen.delete(id)
  else picker.chosen.add(id)
  picker.note = { text: "", tone: "" }
  draw()
}

function titleCard(r) {
  const id = str(r.id)
  const title = str(r.title) || "Untitled"
  const kind = str(r.kind) || pickerKind()
  const kept = picker.kept[id]
  const chosen = picker.chosen.has(id)
  const meta = [str(r.year), str(r.byline) || str(r.subtitle)].filter(Boolean).join(" · ")
  const series = seriesText(r.series)
  const problem = picker.problems[id]
  const info = h(
    "span",
    { class: "info" },
    h("span", { class: "title", text: title }),
    meta && h("span", { class: "meta", text: meta }),
    series && h("span", { class: "series", text: series }),
    problem && h("span", { class: "problem", text: problem }),
  )
  const status = kept && statusLabel(kind, str(kept.status))
  const badge =
    kept &&
    h(
      "span",
      { class: "badge" },
      h("span", { "aria-hidden": "true", text: "✓" }),
      h("span", { text: "In library" }),
      status && h("span", { class: "status", text: status }),
    )
  const art = h(
    "span",
    { class: "art" },
    cover(r.image, title, kind),
    chosen && h("span", { class: "check", "aria-hidden": "true", text: "✓" }),
  )
  if (kept || picker.canAdd === false) {
    return h("div", { class: `card${kept ? " kept" : ""}`, role: "listitem" }, art, info, badge)
  }
  return h(
    "div",
    { role: "listitem" },
    h(
      "button",
      {
        class: `card${chosen ? " chosen" : ""}`,
        type: "button",
        "aria-pressed": chosen ? "true" : "false",
        "data-key": `t:${id}`,
        off: picker.adding,
        onclick: () => toggle(id),
      },
      art,
      info,
    ),
  )
}

function segmented(label, options, current, choose, keyPrefix) {
  return h(
    "div",
    { class: "segmented", role: "group", "aria-label": label },
    options.map(([value, text]) =>
      h("button", {
        type: "button",
        text,
        "aria-pressed": value === current ? "true" : "false",
        "data-key": `${keyPrefix}:${value}`,
        off: picker.adding,
        onclick: () => choose(value),
      }),
    ),
  )
}

function footer() {
  if (!picker.results || !picker.results.length || picker.failed) return null
  if (picker.canAdd === false) {
    return h("div", { class: "foot" }, h("p", { class: "note", role: "status", text: readOnlyText("nothing can be added") }))
  }
  const n = picker.chosen.size
  const fresh = picker.results.filter((r) => !picker.kept[str(r.id)]).length
  const text = picker.note.text || (n ? `${n} selected` : fresh ? "Pick one or more to add." : "Everything here is in your library.")
  return h(
    "div",
    { class: "foot" },
    h("p", { class: `note ${picker.note.tone}`, role: "status", "aria-live": "polite", text }),
    fresh > 0 &&
      h("button", {
        class: "primary",
        type: "button",
        "data-key": "add",
        off: n === 0 || picker.adding,
        text: picker.adding ? "Adding…" : n > 1 ? `Add ${n}` : "Add",
        onclick: add,
      }),
  )
}

function draw() {
  redraw(root, () => {
    const kind = pickerKind()
    const results = picker.results || []
    const sub = picker.failed
      ? ""
      : picker.results === null
        ? picker.query
          ? `Searching for “${picker.query}”…`
          : "Searching…"
        : `${plural(results.length, kind)}${picker.query ? ` for “${picker.query}”` : ""}`
    const head = h(
      "header",
      { class: "head" },
      h("div", {}, h("h1", { text: "Add to your library" }), sub && h("p", { text: sub })),
      results.length > 0 &&
        segmented(
          "Layout",
          [
            ["grid", "Grid"],
            ["list", "List"],
          ],
          picker.layout,
          (v) => {
            picker.layout = v
            draw()
          },
          "layout",
        ),
    )
    const tools =
      results.length > 0 && picker.canAdd !== false && results.some((r) => !picker.kept[str(r.id)])
        ? h(
            "div",
            { class: "tools" },
            h("span", { class: "label", text: "Add as" }),
            segmented(
              "Status for added titles",
              statusIds.map((s) => [s, statusLabel(kind, s)]),
              picker.status,
              (v) => {
                picker.status = v
                draw()
              },
              "status",
            ),
          )
        : null
    let body
    if (picker.failed) body = h("p", { class: "empty note error", role: "alert", text: picker.failed })
    else if (picker.results === null) body = h("p", { class: "empty", text: "Waiting for the catalog…" })
    else if (!results.length) body = h("p", { class: "empty", text: "No matches. Ask for another search." })
    else body = h("div", { class: `titles ${picker.layout}`, role: "list" }, results.map(titleCard))
    root.replaceChildren(head, tools || "", h("div", { class: "body" }, body), footer() || "")
  })
}

function forget() {
  picker.chosen.clear()
  picker.problems = {}
  picker.note = { text: "", tone: "" }
}

async function addTitles(items) {
  let text
  try {
    text = await host.callTool("add_title", { items })
  } catch (err) {
    if (!rowsOf(err.message)) throw err
    text = err.message
  }
  const rows = rowsOf(text)
  if (!rows || !rows.length) throw new Error(unclear)
  return rows
}

async function add() {
  const kind = pickerKind()
  const byId = new Map((picker.results || []).map((r) => [str(r.id), r]))
  const ids = [...picker.chosen].filter((id) => byId.has(id))
  if (!ids.length) return
  picker.adding = true
  picker.problems = {}
  picker.note = { text: ids.length > 1 ? `Adding ${ids.length}…` : "Adding…", tone: "" }
  draw()
  const status = picker.status
  try {
    const list = await addTitles(ids.map((id) => ({ kind: str(byId.get(id).kind) || kind, provider_id: id, status })))
    const added = []
    let failed = 0
    for (const row of list) {
      const id = str(row.provider_id)
      if (!byId.has(id)) continue
      if (row.error) {
        picker.problems[id] = friendly(new Error(str(row.error)), "nothing can be added")
        failed++
        if (/\bforbidden\b/i.test(str(row.error))) picker.canAdd = false
        continue
      }
      picker.kept[id] = { id: str(row.id), status: str(row.status) || status }
      picker.chosen.delete(id)
      added.push(`“${str(row.title) || str(byId.get(id).title)}”`)
    }
    picker.note = failed
      ? { text: `${added.length ? `Added ${added.length}. ` : ""}${plural(failed, kind)} couldn't be added.`, tone: "error" }
      : { text: added.length === 1 ? `Added ${added[0]}.` : `Added ${added.length}.`, tone: "done" }
    if (added.length) {
      host.tellModel(`From the title picker, the user added to their Arza library as “${statusLabel(kind, status)}”: ${added.join(", ")}.`)
    }
  } catch (err) {
    const text = friendly(err, "nothing can be added")
    if (/\bforbidden\b/i.test(err instanceof Error ? err.message : "")) picker.canAdd = false
    picker.note = { text, tone: "error" }
  } finally {
    picker.adding = false
    draw()
  }
}

host.on("ui/notifications/tool-input", (p) => {
  const args = p.arguments || {}
  Object.assign(picker, { kind: str(args.kind), query: str(args.query), results: null, failed: "" })
  forget()
  draw()
})

host.on("ui/notifications/tool-result", (p) => {
  const text = textOf(p)
  const rows = p.isError ? null : rowsOf(text)
  picker.failed = rows ? "" : p.isError ? sentence(text || "The search didn't work.") : unclear
  if (rows) {
    picker.results = rows.filter((r) => str(r.id))
    const meta = (p._meta && p._meta["arza/picker"]) || {}
    if (meta.in_library && typeof meta.in_library === "object") picker.kept = meta.in_library
    if (typeof meta.can_add === "boolean") picker.canAdd = meta.can_add
    if (!picker.adding) forget()
  }
  draw()
})

host.on("ui/notifications/tool-cancelled", () => {
  picker.failed = "The search was stopped."
  draw()
})

draw()
host.connect("Arza title picker").catch((err) => {
  picker.failed = err instanceof Error ? err.message : String(err)
  draw()
})
