import { useCallback, useState } from "react"

export function usePersistentSet(key: string) {
  const [set, setSet] = useState<Set<string>>(() => {
    try {
      return new Set(JSON.parse(localStorage.getItem(key) ?? "[]") as string[])
    } catch {
      return new Set()
    }
  })
  const toggle = useCallback(
    (value: string, on: boolean) => {
      setSet((prev) => {
        if (prev.has(value) === on) return prev
        const next = new Set(prev)
        if (on) next.add(value)
        else next.delete(value)
        try {
          localStorage.setItem(key, JSON.stringify([...next]))
        } catch {
          /* storage unavailable */
        }
        return next
      })
    },
    [key],
  )
  return [set, toggle] as const
}
