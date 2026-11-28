export function fmtNumber(n: number | undefined | null, maxDecimals = 2): string {
  if (n === undefined || n === null || Number.isNaN(n)) return "0"
  return new Intl.NumberFormat(undefined, { maximumFractionDigits: maxDecimals }).format(n)
}

export function fmtMoney(n: number | undefined | null, currency = "USD"): string {
  const val = n ?? 0
  try {
    return new Intl.NumberFormat(undefined, { style: "currency", currency, maximumFractionDigits: 2 }).format(val)
  } catch {
    return `${fmtNumber(val, 2)} ${currency}`
  }
}

export function fmtBytes(bytes: number | undefined | null): string {
  if (!bytes || bytes <= 0) return "0 B"
  const units = ["B", "KB", "MB", "GB", "TB"]
  let i = 0
  let v = bytes
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${fmtNumber(v, i === 0 ? 0 : 1)} ${units[i]}`
}

export function fmtDuration(sec: number | undefined | null): string {
  if (!sec || sec <= 0) return "0:00"
  const s = Math.floor(sec)
  const m = Math.floor(s / 60)
  const rem = s % 60
  return `${m}:${rem.toString().padStart(2, "0")}`
}

export function fmtRelative(iso: string | undefined): string {
  if (!iso) return ""
  const diff = (Date.now() - new Date(iso).getTime()) / 1000
  if (diff < 60) return "just now"
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`
  if (diff < 86400 * 7) return `${Math.floor(diff / 86400)}d ago`
  return new Date(iso).toLocaleDateString()
}

export function todayISO(): string {
  return new Date().toISOString().slice(0, 10)
}

export function currentMonthISO(): string {
  return new Date().toISOString().slice(0, 7)
}

export function coverUrl(md: Record<string, unknown> | undefined, size: "s" | "l" = "s"): string | undefined {
  if (!md) return undefined
  const poster = md.poster as Record<string, string> | undefined
  if (poster?.[size]) return `/media/${poster[size]}`
  if (typeof md.poster_url === "string" && md.poster_url) return md.poster_url
  return undefined
}
