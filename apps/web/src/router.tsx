import type { QueryClient } from "@tanstack/react-query"
import { createRootRouteWithContext, createRoute, createRouter, lazyRouteComponent, Outlet, redirect } from "@tanstack/react-router"
import { ApiError } from "@/api/client"
import { meQuery } from "@/api/hooks"
import { AppShell, NotesHome, NotesLayout } from "@/components/app-shell"
import { RouteError } from "@/components/route-error"
import { LoginPage } from "@/features/auth/login-page"
import { InvitePage } from "@/features/auth/setup-pages"
import type { SettingsTab } from "@/features/settings/settings-page"
import type { HealthSearch } from "@/features/health/health-page"
import type { FoodSearch } from "@/features/food/food-hub"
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
  component: InvitePage,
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
    if (me) throw redirect({ to: "/today" })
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
const notesIndexRoute = createRoute({ getParentRoute: () => notesRoute, path: "/", component: NotesHome })

const noteRoute = createRoute({
  getParentRoute: () => notesRoute,
  path: "$noteId",
  component: lazyRouteComponent(() => import("@/features/notes/note-page"), "NotePage"),
  validateSearch: (s: Record<string, unknown>): { focus?: "title" } => (s.focus === "title" ? { focus: "title" } : {}),
})

export type CalendarSearch = {
  view?: "month" | "week"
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
    view: s.view === "week" ? "week" : s.view === "month" ? "month" : undefined,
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

const trashRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/trash",
  component: lazyRouteComponent(() => import("@/features/history/trash-page"), "TrashPage"),
})

const ownMusicRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/music",
  component: lazyRouteComponent(() => import("@/features/music/music-page"), "MusicPage"),
  validateSearch: (s: Record<string, unknown>): MusicSearch =>
    s.tab === "playlists" || s.tab === "albums" || s.tab === "artists" ? { tab: s.tab } : {},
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
})

const watchRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/watch",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "WatchPage"),
  validateSearch: (s: Record<string, unknown>): { only?: "movie" | "show" } =>
    s.only === "movie" || s.only === "show" ? { only: s.only } : {},
})

const moviesRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/movies",
  beforeLoad: () => {
    throw redirect({ to: "/library/watch", search: { only: "movie" }, replace: true })
  },
})

const showsRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/shows",
  beforeLoad: () => {
    throw redirect({ to: "/library/watch", search: { only: "show" }, replace: true })
  },
})

const booksRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/books",
  component: lazyRouteComponent(() => import("@/features/library/library-page"), "BooksPage"),
})

// Albums are part of Music: the old list lands there.
const musicRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/music",
  beforeLoad: () => {
    throw redirect({ to: "/music", replace: true })
  },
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
        exercise: str(s.exercise),
        recipe: str(s.recipe),
        view: s.view === "body" || s.view === "workouts" ? s.view : s.view === "things" ? "workouts" : undefined,
      }).filter(([, v]) => v !== undefined),
    ) as HealthSearch,
})

const foodRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/food",
  component: lazyRouteComponent(() => import("@/features/food/food-hub"), "FoodPage"),
  validateSearch: (s: Record<string, unknown>): FoodSearch =>
    Object.fromEntries(
      Object.entries({
        tab: s.tab === "recipes" || s.tab === "foods" ? "recipes" : undefined,
        date: str(s.date),
        recipe: str(s.recipe),
      }).filter(([, v]) => v !== undefined),
    ) as FoodSearch,
})

const cookRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/food/cook/$id",
  component: lazyRouteComponent(() => import("@/features/kitchen/cook-page"), "CookPage"),
})

// The Kitchen and recipes became part of Food: old links land there.
const toFood = (path: string, search: (s: Record<string, unknown>, params: Record<string, string>) => FoodSearch) =>
  createRoute({
    getParentRoute: () => appRoute,
    path,
    beforeLoad: ({ search: s, params }) => {
      throw redirect({ to: "/food", search: search(s as Record<string, unknown>, params as Record<string, string>), replace: true })
    },
  })

const kitchenRoute = toFood("/kitchen", () => ({}))
const oldCookRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/kitchen/cook/$id",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/food/cook/$id", params: { id: (params as { id: string }).id }, replace: true })
  },
})

// Food, Recipes, Training and Body became Health: old links land there.
const toHealth = (path: string, search: (s: Record<string, unknown>, params: Record<string, string>) => HealthSearch) =>
  createRoute({
    getParentRoute: () => appRoute,
    path,
    beforeLoad: ({ search: s, params }) => {
      throw redirect({ to: "/health", search: search(s as Record<string, unknown>, params as Record<string, string>), replace: true })
    },
  })

const recipesRoute = toFood("/recipes", () => ({ tab: "recipes" }))
const recipesItemRoute = toFood("/recipes/$id", (_, p) => ({ recipe: p.id }))
const trainingRoute = toHealth("/training", (s) => ({ workout: str(s.workout), routine: str(s.routine) }))
const bodyRoute = toHealth("/body", () => ({ view: "body" }))

const todayRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/today",
  component: lazyRouteComponent(() => import("@/features/today/today-page"), "TodayPage"),
  validateSearch: (s: Record<string, unknown>): { date?: string } =>
    typeof s.date === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s.date) ? { date: s.date } : {},
})

const weekRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/week",
  component: lazyRouteComponent(() => import("@/features/today/week-page"), "WeekPage"),
  validateSearch: (s: Record<string, unknown>): { date?: string } =>
    typeof s.date === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s.date) ? { date: s.date } : {},
})

const libraryRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library",
  component: lazyRouteComponent(() => import("@/features/library/hall"), "LibraryHall"),
})

const titleRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/$id",
  component: lazyRouteComponent(() => import("@/features/library/title-page"), "TitlePage"),
})

const articleReadRoute = createRoute({
  getParentRoute: () => appRoute,
  path: "/library/$id/read",
  component: lazyRouteComponent(() => import("@/features/library/article-reader"), "ArticleReader"),
})

const routeTree = rootRoute.addChildren([
  connectRoute,
  homeRoute,
  loginRoute,
  inviteRoute,
  appRoute.addChildren([
    filesRoute,
    fileRoute,
    notesRoute.addChildren([notesIndexRoute, noteRoute]),
    calendarRoute,
    settingsRoute,
    trashRoute,
    ownMusicRoute,
    musicItemRoute,
    photosRoute,
    photoAlbumRoute,
    watchRoute,
    moviesRoute,
    showsRoute,
    booksRoute,
    todayRoute,
    weekRoute,
    libraryRoute,
    titleRoute,
    articleReadRoute,
    kitchenRoute,
    cookRoute,
    oldCookRoute,
    musicRoute,
    podcastsRoute,
    articlesRoute,
    recipesRoute,
    recipesItemRoute,
    foodRoute,
    trainingRoute,
    bodyRoute,
    healthRoute,
    moneyRoute,
  ]),
])

export function makeRouter(queryClient: QueryClient) {
  return createRouter({ routeTree, context: { queryClient }, defaultPreload: "intent", defaultErrorComponent: RouteError })
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof makeRouter>
  }
}
