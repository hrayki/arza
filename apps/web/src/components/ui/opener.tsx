import { useEffect, useState } from "react"

function openedBy() {
  const at = document.activeElement
  const menu = at?.closest("[role=menu]")?.getAttribute("aria-labelledby")
  return menu ? document.getElementById(menu) : at
}

export function BackToOpener() {
  const [opener] = useState(openedBy)
  useEffect(
    () => () => {
      if (document.activeElement === document.body && opener instanceof HTMLElement) opener.focus({ preventScroll: true })
    },
    [opener],
  )
  return null
}
