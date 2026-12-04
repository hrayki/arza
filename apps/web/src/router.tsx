import type { QueryClient } from "@tanstack/react-query"
import { createRootRouteWithContext, createRoute, createRouter, lazyRouteComponent, Outlet, redirect } from "@tanstack/react-router"
import { ApiError } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { AppShell, NotesHome, NotesLayout } from "@/components/app-shell"
import { NotFound, RouteError } from "@/components/route-error"
import { LoginPage } from "@/features/auth/login-page"
import { SetupPage } from "@/features/auth/setup-pages"
import type { SettingsTab } from "@/features/settings/settings-page"
import type { HealthSearch } from "@/features/health/health-page"
import type { MusicSearch } from "@/features/music/music-page"
import type { MoneySearch } from "@/features/money/money-page"

const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({ component: Outlet })

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: LoginPage,
  validateSearch: (s: Record<string, unknown>): { next?: string } => (typeof s.next === "string" ? { next: s.next } : {}),
})

const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/join/$token",
  component: SetupPage,
})

const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/reset/$token",
  component: lazyRouteComponent(() => import("@/features/auth/password-reset-page"), "ResetPasswordPage"),
})

const connectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/oauth/consent",
  component: lazyRouteComponent(() => import("@/features/auth/connect-page"), "ConnectPage"),
  beforeLoad: async ({ context, location }) => {
    try {
      await context.queryClient.ensureQueryData(meQuery)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) throw redirect({ to: "/login", search: { next: location.href } })
      throw err
    }
  },
})

const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: () => null,
  beforeLoad: async ({ context }) => {
    const me = await context.queryClient.ensureQueryData(meQuery).catch(() => null)
    if (me) throw redirect({ to: "/calendar" })
    throw redirect({ to: "/login" })
  },
})

const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "app",
  component: AppShell,
  beforeLoad: async ({ context, location }) => {
    try {
      await context.queryClient.ensureQueryData(meQuery)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        throw redirect({ to: "/login", search: { next: location.href } })
      }
      throw err
    }
  },
})

const notesRoute = createRoute({ getParentRoute: () => appRoute, path: "/notes", component: NotesLayout })
const notesIndexRoute = createRoute({
  getParentRoute: () => notesRoute,
  path: "/",
  component: NotesHome,
  validateSearch: (s: Record<string, unknown>): { folder?: string } => (typeof s.folder === "string" ? { folder: s.folder } : {}),
})

const noteRoute = createRoute({
  getParentRoute: () => notesRoute,
  path: "$noteId",
  component: lazyRouteComponent(() => import("@/features/notes/note-page"), "NotePage"),
  validateSearch: (s: Record<string, unknown>): { focus?: "title" } => (s.focus === "title" ? { focus: "title" } : {}),
})

export type CalendarSearch = {
  view?: "month" | "week" | "day"
  date?: string
  event?: string
  create?: boolean
  tasks?: "upcoming" | "done"
  task?: string
}

const calendarRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/calendar",
  component: lazyRouteComponent(() => import("@/features/calendar/calendar-page"), "CalendarPage"),
  validateSearch: (s: Record<string, unknown>): CalendarSearch => ({
    view: s.view === "week" || s.view === "day" || s.view === "month" ? s.view : undefined,
    date: typeof s.date === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s.date) ? s.date : undefined,
    event: typeof s.event === "string" ? s.event : undefined,
    create: s.create === true || s.create === "true" ? true : undefined,
    tasks: s.tasks === "done" ? "done" : ["today", "upcoming", "someday"].includes(s.tasks as string) ? "upcoming" : undefined,
    task: typeof s.task === "string" ? s.task : undefined,
  }),
})

const settingsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/settings",
  component: lazyRouteComponent(() => import("@/features/settings/settings-page"), "SettingsPage"),
  validateSearch: (s: Record<string, unknown>): { tab?: SettingsTab } => ({
    tab: ["account", "devices", "ai", "updates"].includes(s.tab as string) ? (s.tab as SettingsTab) : undefined,
  }),
})

const filesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/files",
  validateSearch: (s: Record<string, unknown>): { folder?: string } => (typeof s.folder === "string" ? { folder: s.folder } : {}),
  component: lazyRouteComponent(() => import("@/features/files/files-page"), "FilesPage"),
})

const fileRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/files/$id",
  component: lazyRouteComponent(() => import("@/features/files/file-page"), "FilePage"),
})

const ownMusicRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/music",
  component: lazyRouteComponent(() => import("@/features/music/music-page"), "MusicPage"),
  validateSearch: (s: Record<string, unknown>): MusicSearch =>
    s.tab === "playlists" || s.tab === "albums" || s.tab === "artists" || s.tab === "stats" ? { tab: s.tab } : {},
})

const photosRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/photos",
  component: lazyRouteComponent(() => import("@/features/photos/photos-page"), "PhotosPage"),
})

const photoAlbumRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/photos/albums/$id",
  component: lazyRouteComponent(() => import("@/features/photos/photos-page"), "PhotoAlbumPage"),
})

const musicItemRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/music/$id",
  component: lazyRouteComponent(() => import("@/features/music/music-item-page"), "MusicItemPage"),
  validateSearch: (s: Record<string, unknown>): { track?: string } => (typeof s.track === "string" ? { track: s.track } : {}),
})

const moviesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/movies",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "MoviesPage"),
})

const showsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/shows",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "ShowsPage"),
})

const booksRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/books",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "BooksPage"),
})

const podcastsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/podcasts",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "PodcastsPage"),
})

const articlesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/articles",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "ArticlesPage"),
})

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined)

const moneyRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/money",
  component: lazyRouteComponent(() => import("@/features/money/money-page"), "MoneyPage"),
  validateSearch: (s: Record<string, unknown>): MoneySearch => ({
    ...(typeof s.month === "string" && /^\d{4}-\d{2}$/.test(s.month) ? { month: s.month } : {}),
    ...(s.view === "transactions" || s.view === "reports" ? { view: "transactions" } : {}),
    ...(str(s.tx) ? { tx: str(s.tx) } : {}),
    ...(str(s.account) ? { account: str(s.account) } : {}),
  }),
})

const healthRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/health",
  component: lazyRouteComponent(() => import("@/features/health/health-page"), "HealthPage"),
  validateSearch: (s: Record<string, unknown>): HealthSearch =>
    Object.fromEntries(
      Object.entries({
        date: str(s.date),
        workout: str(s.workout),
        routine: str(s.routine),
        view: s.view === "workouts" ? "workouts" : undefined,
      }).filter(([, v]) => v !== undefined),
    ) as HealthSearch,
})

const libraryRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "MediaPage"),
})

const gamesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/games",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "GamesPage"),
})

const activityRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/activity",
  component: lazyRouteComponent(() => import("@/features/history/activity-page"), "ActivityPage"),
})

const titleRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/$id",
  component: lazyRouteComponent(() => import("@/features/library/title-page"), "TitlePage"),
})

const seriesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/series/$id",
  component: lazyRouteComponent(() => import("@/features/library/series-page"), "SeriesPage"),
})

const articleReadRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/$id/read",
  component: lazyRouteComponent(() => import("@/features/library/article-reader"), "ArticleReader"),
})

const openRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/open/$id",
  component: lazyRouteComponent(() => import("@/components/open-page"), "OpenPage"),
})

const notFoundRoute = createRoute({ getParentRoute: () => appRoute, path: "$", component: NotFound })

const routeTree = rootRoute.addChildren([
  connectRoute,
  homeRoute,
  loginRoute,
  inviteRoute,
  resetRoute,
  appRoute.addChildren([
    filesRoute,
    fileRoute,
    notesRoute.addChildren([notesIndexRoute, noteRoute]),
    calendarRoute,
    settingsRoute,
    ownMusicRoute,
    musicItemRoute,
    photosRoute,
    photoAlbumRoute,
    moviesRoute,
    showsRoute,
    booksRoute,
    libraryRoute,
    gamesRoute,
    activityRoute,
    seriesRoute,
    titleRoute,
    articleReadRoute,
    podcastsRoute,
    articlesRoute,
    healthRoute,
    moneyRoute,
    openRoute,
    notFoundRoute,
  ]),
])

export function makeRouter(queryClient: QueryClient) {
  return createRouter({
    routeTree,
    context: { queryClient },
    defaultPreload: "intent",
    defaultErrorComponent: RouteError,
    defaultNotFoundComponent: NotFound,
  })
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof makeRouter>
  }
}
