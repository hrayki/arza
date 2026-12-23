import { useEffect, useState } from "react"

const pause = 200

export function useSettled(words: string) {
  const [settled, setSettled] = useState(words)
  useEffect(() => {
    const t = setTimeout(() => setSettled(words), words ? pause : 0)
    return () => clearTimeout(t)
  }, [words])
  return settled
}
