import { useNavigate } from "@tanstack/react-router"
import { useEffect, useState } from "react"

type Asked = { event?: string; task?: string; photo?: string }

export type CalendarSearch = Asked & {
  view?: "month" | "week" | "day" | "tasks"
  date?: string
  show?: "done"
}

const nothing: Asked = { event: undefined, task: undefined, photo: undefined }

export function useAsked({ event, task, photo }: Asked) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(nothing)
  useEffect(() => {
    if (!event && !task && !photo) return
    setOpen({ event, task, photo })
    void navigate({ to: ".", search: (s) => ({ ...s, ...nothing }), replace: true })
  }, [event, task, photo, navigate])
  return { ...open, open: setOpen, close: () => setOpen(nothing) }
}
