import { type EditorState, StateEffect, StateField } from "@codemirror/state"
import { EditorView } from "@codemirror/view"

type Attention = "away" | "opened" | "writing"

const focusChanged = StateEffect.define<boolean>()

const attention = StateField.define<Attention>({
  create: () => "away",
  update(value, tr) {
    for (const e of tr.effects) if (e.is(focusChanged)) value = !e.value ? "away" : tr.startState.field(everFocused) ? "writing" : "opened"
    return value === "opened" && (tr.selection || tr.docChanged) ? "writing" : value
  },
})

const everFocused = StateField.define<boolean>({
  create: () => false,
  update: (value, tr) => value || tr.effects.some((e) => e.is(focusChanged)),
})

export const watchFocus = [everFocused, attention, EditorView.focusChangeEffect.of((_state, focusing) => focusChanged.of(focusing))]

export const isFocused = (state: EditorState) => state.field(attention) === "writing"

export const isTouched = (state: EditorState, from: number, to: number) =>
  isFocused(state) && state.selection.ranges.some((r) => r.from <= to && r.to >= from)
