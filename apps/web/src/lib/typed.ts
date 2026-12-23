import { useEffect, useRef, useState } from "react"

export function useTyped(value: string, onChange: (value: string) => void): [string, (value: string) => void] {
  const [typed, setTyped] = useState(value)
  const sent = useRef<string[]>([])
  useEffect(() => {
    const at = sent.current.indexOf(value)
    sent.current = at < 0 ? [] : sent.current.slice(at + 1)
    if (at < 0) setTyped(value)
  }, [value])
  return [
    typed,
    (next) => {
      setTyped(next)
      sent.current.push(next)
      onChange(next)
    },
  ]
}
