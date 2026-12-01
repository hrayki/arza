import { useEffect } from "react"

const named: { title: string }[] = []
let base = ""

function apply() {
  const title = named.at(-1)?.title || base
  document.title = title ? `${title} · Arza` : "Arza"
}

export function usePageTitle(title: string) {
  useEffect(() => {
    base = title === "Arza" ? "" : title
    apply()
  }, [title])
}

export function useDocumentTitle(title: string | undefined) {
  useEffect(() => {
    if (!title) return
    const entry = { title }
    named.push(entry)
    apply()
    return () => {
      named.splice(named.indexOf(entry), 1)
      apply()
    }
  }, [title])
}
