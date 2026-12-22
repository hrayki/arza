const answers = new Map<string, () => Response>()
const real = globalThis.fetch
const sent = new Map<string, string>()

globalThis.fetch = async (input, init) => {
  const request = new Request(input, init)
  const { pathname, search } = new URL(request.url)
  if (!pathname.startsWith("/api/")) return real(input, init)
  const answer = answers.get(`${request.method} ${pathname}${search}`)
  if (!answer) throw new Error(`The test's server has no answer for ${request.method} ${pathname}${search}`)
  sent.set(`${request.method} ${pathname}`, await request.text())
  return answer()
}

export const answer = (request: string, body: unknown, status = 200) => answers.set(request, () => Response.json(body, { status }))

export const received = (request: string): unknown => JSON.parse(sent.get(request) || "null")

export const goOffline = () => answers.clear()
