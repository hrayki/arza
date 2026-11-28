import { QueryClientProvider } from "@tanstack/react-query"
import { RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { Dialogs } from "@/components/confirm"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { makeQueryClient, reportUnhandled } from "@/lib/query-client"
import { reloadOnNewVersion } from "@/lib/new-version"
import { keepCache, restoreCache } from "@/lib/persist"
import { reportUncaught } from "@/lib/report-error"
import { trackHistory } from "@/lib/back"
import { makeRouter } from "@/router"
import "./index.css"

// Windows and Linux draw a grey scrollbar with arrows; Apple's overlay ones already suit the page.
if (!/Mac|iPhone|iPad/.test(navigator.userAgent)) document.documentElement.classList.add("drawn-bars")

const queryClient = makeQueryClient()
void restoreCache(queryClient).then(() => keepCache(queryClient))
reportUnhandled()
reportUncaught()
reloadOnNewVersion()

const router = makeRouter(queryClient)
trackHistory(router)

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <TooltipProvider delayDuration={400}>
        <RouterProvider router={router} />
        <Toaster position="bottom-right" />
        <Dialogs />
      </TooltipProvider>
    </QueryClientProvider>
  </StrictMode>,
)
