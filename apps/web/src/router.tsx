import type { QueryClient } from "@tanstack/react-query"
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  lazyRouteComponent,
  Outlet,
  redirect,
  type ParsedLocation,
} from "@tanstack/react-router"
import { ApiError } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { AppShell } from "@/components/app-shell"
import { NotFound, RouteError } from "@/components/route-error"
import { LoginPage } from "@/features/auth/login-page"
import { SetupPage } from "@/features/auth/setup-pages"
import { goOn } from "@/features/auth/use-auth-config"
import { preloadEditor } from "@/features/editor/lazy-editor"
import { HomePage } from "@/features/home/home-page"
import { forgetSession, signedInAs } from "@/lib/session"
import type { SettingsTab } from "@/features/settings/settings-page"
import type { MusicSearch } from "@/features/music/music-page"

async function onlySignedIn({ context, location }: { context: { queryClient: QueryClient }; location: ParsedLocation }) {
  try {
    await context.queryClient.ensureQueryData(meQuery)
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) throw redirect({ to: "/login", search: { next: location.href } })
    throw err
  }
}

const rootRoute = createRootRouteWithContext<{ queryClient: QueryClient }>()({ component: Outlet })

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  component: LoginPage,
  validateSearch: (s: Record<string, unknown>): { next?: string } => (typeof s.next === "string" ? { next: s.next } : {}),
  beforeLoad: async ({ context, search }) => {
    const me = await signedInAs(context.queryClient)
    if (me) throw redirect(goOn(search.next))
    if (me === null) await forgetSession(context.queryClient)
  },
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
  beforeLoad: onlySignedIn,
})

const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "app",
  component: AppShell,
  beforeLoad: onlySignedIn,
})

export type HomeSearch = { task?: string; event?: string; photo?: string }

const homeRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/",
  component: HomePage,
  validateSearch: (s: Record<string, unknown>): HomeSearch => ({
    task: typeof s.task === "string" ? s.task : undefined,
    event: typeof s.event === "string" ? s.event : undefined,
    photo: typeof s.photo === "string" ? s.photo : undefined,
  }),
})

const notesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/notes",
  component: lazyRouteComponent(() => import("@/features/notes/notes-page"), "NotesLayout"),
})
const notesIndexRoute = createRoute({
  getParentRoute: () => notesRoute,
  path: "/",
  component: lazyRouteComponent(() => import("@/features/notes/notes-page"), "NotesHome"),
  validateSearch: (s: Record<string, unknown>): { folder?: string } => (typeof s.folder === "string" ? { folder: s.folder } : {}),
})

const noteRoute = createRoute({
  getParentRoute: () => notesRoute,
  path: "$noteId",
  component: lazyRouteComponent(() => {
    void preloadEditor()
    return import("@/features/notes/note-page")
  }, "NotePage"),
  validateSearch: (s: Record<string, unknown>): { focus?: "title" } => (s.focus === "title" ? { focus: "title" } : {}),
})

export type CalendarSearch = {
  view?: "month" | "week" | "day"
  date?: string
  event?: string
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
    tasks: s.tasks === "done" || s.tasks === "upcoming" ? s.tasks : undefined,
    task: typeof s.task === "string" ? s.task : undefined,
  }),
})

const settingsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/settings",
  component: lazyRouteComponent(() => import("@/features/settings/settings-page"), "SettingsPage"),
  validateSearch: (s: Record<string, unknown>): { tab?: SettingsTab } => ({
    tab: s.tab === "account" || s.tab === "ai" || s.tab === "updates" ? s.tab : undefined,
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
  loginRoute,
  inviteRoute,
  resetRoute,
  appRoute.addChildren([
    homeRoute,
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
