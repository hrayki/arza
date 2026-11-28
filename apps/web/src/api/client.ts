import createClient from "openapi-fetch"
import type { components, paths } from "./schema"

export type EntitySummary = components["schemas"]["EntitySummary"]

export const api = createClient<paths>({ baseUrl: "" })

api.use({
  onResponse({ request, response }) {
    const path = new URL(request.url).pathname
    if (response.status === 401 && !path.startsWith("/api/v1/auth/")) {
      const here = window.location.pathname + window.location.search
      if (!here.startsWith("/login") && !here.startsWith("/join/")) {
        window.location.assign(`/login?next=${encodeURIComponent(here)}`)
      }
    }
  },
})

type Problem = components["schemas"]["ErrorModel"]

export class ApiError extends Error {
  status: number
  problem?: Problem

  constructor(status: number, problem?: Problem) {
    super(problem?.detail || problem?.title || `Request failed (${status})`)
    this.status = status
    this.problem = problem
  }
}

export async function unwrap<T>(p: Promise<{ data?: T; error?: unknown; response: Response }>): Promise<T> {
  const { data, error, response } = await p
  if (!response.ok) throw new ApiError(response.status, error as Problem | undefined)
  return data as T
}

export async function unwrapList<T>(p: Promise<{ data?: T[] | null; error?: unknown; response: Response }>): Promise<T[]> {
  const res = await unwrap(p)
  return res ?? []
}
