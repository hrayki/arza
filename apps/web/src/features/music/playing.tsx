import { lazy, Suspense } from "react"
import { usePlayer } from "./player"

const PlayerBar = lazy(() => import("./player-bar").then((m) => ({ default: m.PlayerBar })))

export function Playing({ compact }: { compact?: boolean }) {
  const { song } = usePlayer()
  return <Suspense>{song && <PlayerBar compact={compact} />}</Suspense>
}
