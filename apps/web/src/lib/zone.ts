export function deviceZone() {
  const { timeZone } = Intl.DateTimeFormat().resolvedOptions()
  return timeZone === "Etc/Unknown" ? "UTC" : timeZone
}

const clocks = new Map<string, Intl.DateTimeFormat>()

function clockIn(zone: string) {
  let clock = clocks.get(zone)
  if (!clock) {
    const parts = { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" } as const
    try {
      clock = new Intl.DateTimeFormat("en-CA", { timeZone: zone, ...parts })
    } catch {
      clock = new Intl.DateTimeFormat("en-CA", { timeZone: "UTC", ...parts })
    }
    clocks.set(zone, clock)
  }
  return clock
}

export function wall(zone: string, at: Date) {
  const said = Object.fromEntries(
    clockIn(zone)
      .formatToParts(at)
      .map((p) => [p.type, p.value]),
  )
  return { day: `${said.year}-${said.month}-${said.day}`, time: `${said.hour}:${said.minute}` }
}

export function wallTime(zone: string, at: string) {
  const { day, time } = wall(zone, new Date(at))
  return `${day}T${time}`
}

const inFull = (zone: string) => new Intl.DateTimeFormat("en", { timeZone: zone, dateStyle: "short", timeStyle: "short" })

export function sameClock(a: string, b: string, from = Date.now()) {
  const month = 30 * 24 * 60 * 60_000
  try {
    const [one, other] = [inFull(a), inFull(b)]
    return Array.from({ length: 12 }, (_, i) => new Date(from + i * month)).every((at) => one.format(at) === other.format(at))
  } catch {
    return true
  }
}
