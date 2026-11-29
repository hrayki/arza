import type { QueryClient } from "@tanstack/react-query"
import { ApiError } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { forgetCache } from "@/lib/persist"

export async function confirmSession(qc: QueryClient, router: { invalidate: () => Promise<void> }, user: string) {
  const me = await qc
    .fetchQuery({ ...meQuery, staleTime: 0 })
    .catch((err: unknown) => (err instanceof ApiError && err.status === 401 ? null : undefined))
  if (me === undefined || me?.username === user) return
  await forgetCache()
  qc.clear()
  await router.invalidate()
}
