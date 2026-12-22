import { useNavigate, useRouter, useRouterState } from "@tanstack/react-router"
import { useId } from "react"

declare module "@tanstack/react-router" {
  interface HistoryState {
    overlay?: string
  }
}

export function useOverlay() {
  const id = useId()
  const router = useRouter()
  const navigate = useNavigate()
  const shown = useRouterState({ select: (s) => s.location.state.overlay === id })
  return {
    shown,
    show: () => void navigate({ to: ".", search: true, state: (was) => ({ ...was, overlay: id }) }),
    hide: () => {
      if (shown) router.history.back()
    },
  }
}
