import { QueryClientProvider } from "@tanstack/react-query"
import { RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Dialogs } from "@/components/confirm"
import { Toaster } from "@/components/ui/sonner"
import { makeQueryClient, reportUnhandled } from "@/lib/query-client"
import { reloadOnNewVersion } from "@/lib/new-version"
import { keepCache, restoreCache } from "@/lib/persist"
import { confirmSession, sessionEnded, watchSession } from "@/lib/session"
import { reportUncaught } from "@/lib/report-error"
import { trackHistory } from "@/lib/back"
import { startEditing } from "@/lib/editing"
import { whenSignedOut } from "@/api/client"
import { makeRouter } from "@/router"
import "./index.css"

if (!/Mac|iPhone|iPad/.test(navigator.userAgent)) document.documentElement.classList.add("drawn-bars")

const queryClient = makeQueryClient()
const restored = restoreCache(queryClient)
void restored.then(() => keepCache(queryClient))
reportUnhandled()
reportUncaught()
reloadOnNewVersion()
startEditing(queryClient)

async function start() {
  await Promise.race([restored, new Promise((r) => setTimeout(r, 400))])
  const router = makeRouter(queryClient)
  trackHistory(router)
  watchSession(queryClient, router)
  whenSignedOut(() => void sessionEnded(queryClient, router))
  for (const match of router.matchRoutes(router.latestLocation))
    void router.loadRouteChunk(router.routesById[match.routeId as keyof typeof router.routesById])?.catch(() => {})
  void restored.then((user) => {
    if (user) void confirmSession(queryClient, router, user)
  })

  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
        <Toaster position="bottom-right" />
        <Dialogs />
      </QueryClientProvider>
    </StrictMode>,
  )
}

void start()
