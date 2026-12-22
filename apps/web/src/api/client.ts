import createClient, { createFinalURL, createQuerySerializer, defaultPathSerializer } from "openapi-fetch"
import { forgetCache } from "@/lib/persist"
import type { ErrorModel, paths } from "./schema"

const querySerializer = createQuerySerializer({ array: { style: "form", explode: false } })

export const api = createClient<paths>({ baseUrl: "", querySerializer })

type Blanks<Path> = Path extends `${string}{${infer Name}}${infer Rest}` ? Name | Blanks<Rest> : never
type Query<Path extends keyof paths> = paths[Path] extends { get: { parameters: { query?: infer Q extends object } } } ? Q : never

export function apiUrl<Path extends keyof paths>(path: Path, blanks: Record<Blanks<Path>, string | number>, query?: Query<Path>): string {
  return createFinalURL(path, {
    baseUrl: "",
    params: { path: blanks, query: { ...query } },
    querySerializer,
    pathSerializer: defaultPathSerializer,
  })
}

api.use({
  onResponse({ request, response }) {
    const path = new URL(request.url).pathname
    if (request.method === "POST" && path.startsWith("/api/v1/auth/") && response.ok) void forgetCache()
    if (response.status === 401 && !path.startsWith("/api/v1/auth/") && path !== "/api/v1/auth/status") {
      const here = window.location.pathname + window.location.search
      void forgetCache().finally(() => window.location.assign(`/login?next=${encodeURIComponent(here)}`))
    }
  },
})

const byStatus: Record<number, string> = {
  400: "The server couldn't read that request",
  403: "That isn't allowed",
  404: "That isn't here any more",
  409: "That changed somewhere else",
  413: "That's too large",
  429: "Too many tries, wait a moment and try again",
  502: "The server isn't answering",
  503: "The server isn't ready yet, try again in a moment",
  504: "The server took too long to answer",
}

const sentence = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

const fieldName = (location?: string) => location?.split(".").pop()?.replace(/_/g, " ")

function problemMessage(status: number, problem: unknown): string {
  if (typeof problem === "string" && problem.trim() && problem.length < 300 && !problem.trimStart().startsWith("<"))
    return sentence(problem.trim())
  const p: Partial<ErrorModel> = typeof problem === "object" && problem !== null ? problem : {}
  const fields = (p.errors ?? []).map((e) => [fieldName(e.location), e.message].filter(Boolean).join(": ")).filter(Boolean)
  if (fields.length) return sentence(fields.join("; "))
  if (p.detail) return sentence(p.detail)
  return byStatus[status] ?? (status >= 500 ? `The server ran into a problem (${status})` : `Request failed (${status})`)
}

export class ApiError extends Error {
  status: number
  problem?: unknown

  constructor(status: number, problem?: unknown) {
    super(problemMessage(status, problem))
    this.status = status
    this.problem = problem
  }

  get isConflict() {
    return this.status === 409
  }

  // A 429 that isn't the server's own answer came from something in front of it, before the request arrived: safe to send again.
  get refusedOnTheWay() {
    return this.status === 429 && (typeof this.problem !== "object" || this.problem === null)
  }
}

export async function unwrap<T>(p: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await p
  if (!response.ok) throw new ApiError(response.status, error)
  return data as T
}
