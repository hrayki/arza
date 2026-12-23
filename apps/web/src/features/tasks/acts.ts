import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import type { TaskEntity } from "@/api/schema"
import { useAdding } from "@/features/adding/adding"
import { useAct, type Act } from "@/features/home/acting"
import { create, saveFirst } from "@/lib/editing"
import { dayName } from "@/lib/dates"
import { newId } from "@/lib/new-id"
import { dueLabel, isDone } from "./api"
import type { NewTask } from "./quick-add"
import { aboutTask } from "./understood"

const named = ({ title }: { title: string }) => `“${title || "Untitled"}”`

const completing = (task: TaskEntity, done: boolean): Act => ({
  guess: [{ ...task, properties: { ...task.properties, done } }],
  ask: async (signal) => {
    await saveFirst(task.id)
    const body = { done, due_date: task.properties.due_date }
    return [await unwrap(api.POST("/api/v1/tasks/{id}/complete", { params: { path: { id: task.id } }, body, signal }))]
  },
  failed: done ? `${named(task)} isn't done yet` : `${named(task)} is still done`,
  said: done
    ? ([now]) =>
        now.type === "task" && !isDone(now) && now.properties.due_date
          ? `Done. Next: ${dueLabel(now.properties.due_date)}`
          : `Done: ${named(task)}`
    : undefined,
  undo: done ? () => completing(task, false) : undefined,
})

export const mostMoved = 1000

type Move = { task: TaskEntity; to: string }

const moving = (moves: Move[], said?: Act["said"]): Act => ({
  guess: moves.map(({ task, to }) => ({ ...task, properties: { ...task.properties, due_date: to } })),
  ask: async (signal) => {
    for (const { task } of moves) await saveFirst(task.id)
    const tasks = moves.map(({ task, to }) => ({ id: task.id, due_date: to }))
    return unwrap(api.POST("/api/v1/tasks/reschedule", { body: { tasks }, signal }))
  },
  failed: moves.length === 1 ? `${named(moves[0].task)} wasn't moved` : "The tasks weren't moved",
  said,
  undo: said && (() => moving(moves.map(({ task }) => ({ task, to: task.properties.due_date ?? "" })))),
})

const moved = (task: TaskEntity) => {
  const { due_date: due } = task.properties
  const day = due && dayName(due)
  return day && day.startsWith("To") ? day.toLowerCase() : day
}

export function useTaskActs() {
  const act = useAct()
  const add = useAct({ inTurn: false })
  const { confirm } = useAdding()
  return useMemo(
    () => ({
      complete: (task: TaskEntity) => act(completing(task, !isDone(task))),
      move: (tasks: TaskEntity[], to: string) =>
        act(
          moving(
            tasks.map((task) => ({ task, to })),
            (now) =>
              `Moved ${now.length === 1 ? named(now[0]) : `${now.length} tasks`} to ${now[0].type === "task" ? moved(now[0]) : "another day"}`,
          ),
        ),
      add: (task: NewTask, shownFor?: string) => {
        const id = newId()
        const at = new Date().toISOString()
        add({
          guess: [{ id, type: "task", version: 0, created_at: at, updated_at: at, ...task }],
          ask: async () => {
            const made = await create({ id, type: "task", ...task })
            if (!made) return []
            if (shownFor && task.properties.due_date !== shownFor) confirm(made, aboutTask(task))
            return [made]
          },
          failed: `${named(task)} wasn't added`,
        })
      },
    }),
    [act, add, confirm],
  )
}
