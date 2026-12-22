import type { QueryClient } from "@tanstack/react-query"
import type { AnyRouter } from "@tanstack/react-router"
import { api, ApiError, unwrap } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { keys } from "@/api/keys"
import type { AuthStatus } from "@/api/schema"
import { unfinishedEvents } from "@/features/calendar/unfinished"
import { dropEverything, hasUnsaved, holdInMemory } from "@/lib/editing"
import { forgetCache } from "@/lib/persist"
import { forgetStored } from "@/lib/stored"

const ended = "signed-out"
const door = /^\/(login|join|reset)(\/|$)/
const channel = typeof BroadcastChannel === "undefined" ? undefined : new BroadcastChannel("arza")

async function forget(qc: QueryClient) {
  qc.removeQueries({ queryKey: keys.me })
  forgetStored()
  await forgetCache()
}

export async function signedInAs(qc: QueryClient): Promise<AuthStatus | null | undefined> {
  return qc
    .fetchQuery({ ...meQuery, staleTime: 0 })
    .catch((err: unknown) => (err instanceof ApiError && err.status === 401 ? null : undefined))
}

export async function forgetSession(qc: QueryClient) {
  holdInMemory()
  unfinishedEvents.hold()
  await forget(qc)
}

type Going = Pick<AnyRouter, "navigate">

let leaving: Promise<void> | undefined

export function sessionEnded(qc: QueryClient, router: Going): Promise<void> {
  leaving ??= forgetSession(qc)
    .then(async () => {
      const { pathname, search } = window.location
      if (door.test(pathname)) return
      const waiting = hasUnsaved() || unfinishedEvents.held().length > 0
      await router.navigate({ to: "/login", search: { next: pathname + search }, reloadDocument: !waiting })
    })
    .finally(() => (leaving = undefined))
  return leaving
}

export function watchSession(qc: QueryClient, router: Going) {
  if (channel) channel.onmessage = (e) => e.data === ended && void sessionEnded(qc, router)
}

export async function confirmSession(qc: QueryClient, router: Going, user: string) {
  const me = await signedInAs(qc)
  if (me === null || (me && me.username !== user)) await sessionEnded(qc, router)
}

export async function signOut(qc: QueryClient) {
  await unwrap(api.POST("/api/v1/auth/logout"))
  dropEverything()
  await forget(qc)
  channel?.postMessage(ended)
  window.location.assign("/login")
}

export function signedIn(qc: QueryClient, me: AuthStatus) {
  qc.clear()
  qc.setQueryData(meQuery.queryKey, me)
  unfinishedEvents.resume()
}
