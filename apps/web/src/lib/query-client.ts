import { MutationCache, QueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { ApiError } from "@/api/client"

const message = (err: unknown) =>
  err instanceof Error && err.message ? err.message.charAt(0).toUpperCase() + err.message.slice(1) : "Something went wrong"

export function makeQueryClient() {
  return new QueryClient({
    mutationCache: new MutationCache({
      onError: (err, _vars, _ctx, mutation) => {
        if (!mutation.options.onError && !mutation.meta?.quiet) toast.error(message(err))
      },
    }),
    defaultOptions: {
      queries: {
        staleTime: 10_000,
        retry: (count, err) => (!(err instanceof ApiError && err.status < 500) || err.refusedOnTheWay) && count < 2,
        throwOnError: (err, query) => query.state.data === undefined && !(err instanceof ApiError && err.status < 500),
      },
      mutations: { networkMode: "always", retry: (count, err) => err instanceof ApiError && err.refusedOnTheWay && count < 2 },
    },
  })
}

export function reportUnhandled() {
  window.addEventListener("unhandledrejection", (e) => {
    const err = e.reason
    if (err instanceof DOMException && err.name === "AbortError") return
    toast.error(message(err))
  })
}
