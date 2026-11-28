import { useQuery } from "@tanstack/react-query"
import { createRootRoute, createRoute, createRouter, Outlet, useLocation } from "@tanstack/react-router"
import { api, unwrap } from "@/api/client"
import { AppShell } from "@/components/app-shell"
import { RouteError } from "@/components/route-error"
import { Toaster } from "@/components/ui/sonner"
import { ActivityPage } from "@/features/activity/activity-page"
import { JoinPage, LoginPage, OAuthConsentPage } from "@/features/auth/auth-pages"
import { ConnectPage } from "@/features/connect/connect-page"
import { FilesPage } from "@/features/files/files-page"
import { FoodPage } from "@/features/ledgers/food-page"
import { MoneyPage } from "@/features/ledgers/money-page"
import { TrainingPage } from "@/features/ledgers/training-page"
import { MediaPage } from "@/features/media/media-page"
import { MusicPage } from "@/features/music/music-page"
import { NotesPage } from "@/features/notes/notes-page"
import { SchedulePage } from "@/features/schedule/schedule-page"
import { SettingsPage } from "@/features/settings/settings-page"

function RootLayout() {
  const { pathname } = useLocation()
  const isPublic = pathname === "/login" || pathname.startsWith("/join/")

  const auth = useQuery({
    queryKey: ["auth-status"],
    queryFn: () => unwrap(api.GET("/api/v1/auth/status")),
    retry: false,
  })

  if (isPublic) {
    return (
      <>
        <Outlet />
        <Toaster />
      </>
    )
  }

  if (auth.isLoading) {
    return <div className="flex h-dvh items-center justify-center bg-background text-sm text-muted-foreground">Loading...</div>
  }

  if (!auth.data?.signed_in) {
    return (
      <>
        <LoginPage />
        <Toaster />
      </>
    )
  }

  if (pathname === "/oauth/consent") {
    return (
      <>
        <OAuthConsentPage />
        <Toaster />
      </>
    )
  }

  return (
    <AppShell>
      <Outlet />
      <Toaster />
    </AppShell>
  )
}

const rootRoute = createRootRoute({
  component: RootLayout,
  errorComponent: RouteError,
})

const indexRoute = createRoute({ getParentRoute: () => rootRoute, path: "/", component: ActivityPage })
const loginRoute = createRoute({ getParentRoute: () => rootRoute, path: "/login", component: LoginPage })
const joinRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/join/$token",
  component: function JoinRoute() {
    const { token } = joinRoute.useParams()
    return <JoinPage token={token} />
  },
})
const consentRoute = createRoute({ getParentRoute: () => rootRoute, path: "/oauth/consent", component: OAuthConsentPage })
const scheduleRoute = createRoute({ getParentRoute: () => rootRoute, path: "/schedule", component: SchedulePage })
const notesRoute = createRoute({ getParentRoute: () => rootRoute, path: "/notes", component: NotesPage })
const filesRoute = createRoute({ getParentRoute: () => rootRoute, path: "/files", component: FilesPage })
const booksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/books",
  component: () => <MediaPage title="Books" kinds={["book"]} />,
})
const moviesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/movies",
  component: () => <MediaPage title="Movies & shows" kinds={["movie", "show"]} />,
})
const gamesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/games",
  component: () => <MediaPage title="Games" kinds={["game"]} />,
})
const podcastsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/podcasts",
  component: () => <MediaPage title="Podcasts" kinds={["podcast"]} />,
})
const articlesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/articles",
  component: () => <MediaPage title="Articles" kinds={["article"]} />,
})
const musicRoute = createRoute({ getParentRoute: () => rootRoute, path: "/music", component: MusicPage })
const moneyRoute = createRoute({ getParentRoute: () => rootRoute, path: "/money", component: MoneyPage })
const foodRoute = createRoute({ getParentRoute: () => rootRoute, path: "/food", component: FoodPage })
const trainingRoute = createRoute({ getParentRoute: () => rootRoute, path: "/training", component: TrainingPage })
const connectRoute = createRoute({ getParentRoute: () => rootRoute, path: "/connect", component: ConnectPage })
const settingsRoute = createRoute({ getParentRoute: () => rootRoute, path: "/settings", component: SettingsPage })

const routeTree = rootRoute.addChildren([
  indexRoute,
  loginRoute,
  joinRoute,
  consentRoute,
  scheduleRoute,
  notesRoute,
  filesRoute,
  booksRoute,
  moviesRoute,
  gamesRoute,
  podcastsRoute,
  articlesRoute,
  musicRoute,
  moneyRoute,
  foodRoute,
  trainingRoute,
  connectRoute,
  settingsRoute,
])

export const router = createRouter({ routeTree })

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}
