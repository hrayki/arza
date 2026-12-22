export const startPage = "/calendar"

export function safeNext(next: string | undefined) {
  if (!next || !next.startsWith("/") || /^\/[/\\]/.test(next) || /[\\\u0000- \u007f]/.test(next)) return startPage
  try {
    return new URL(next, window.location.origin).origin === window.location.origin ? next : startPage
  } catch {
    return startPage
  }
}

export function goOn(next: string | undefined) {
  const href = safeNext(next)
  return { href, reloadDocument: href.startsWith("/oauth/") }
}
