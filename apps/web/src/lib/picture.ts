import { useState } from "react"

export function usePicture(src?: string) {
  const [failed, setFailed] = useState<string>()
  return { src: src && src !== failed ? src : undefined, onError: () => setFailed(src) }
}
