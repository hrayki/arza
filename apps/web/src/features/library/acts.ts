import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import type { BookEntity, EpisodeEntity, TitleEntity, TitleStatus, UpNextItem } from "@/api/schema"
import { useAct, type Act } from "@/features/home/acting"
import { withoutUpNext, withUpNext } from "@/features/home/shown"
import { saveFirst } from "@/lib/editing"
import { statusLabel } from "./api"
import { kindInfo } from "./kinds"

const named = ({ title }: { title: string }) => `“${title || "Untitled"}”`

export function episodeCode({ item }: UpNextItem, { properties: { season = 0, number = 0 } }: EpisodeEntity) {
  return item.type === "show" && season > 0 ? `S${season}E${number}` : ""
}

const setStatus = async (id: string, status: TitleStatus | null, signal: AbortSignal) =>
  unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties: { status } }, signal }))

function afterwards(u: UpNextItem, episode: EpisodeEntity): UpNextItem | undefined {
  const { following_episode: following, ...rest } = u
  const counted = { ...rest, watched: u.watched + 1, remaining: u.remaining - 1 }
  if (following) return { ...counted, next_episode: following, aired: following.metadata.aired }
  return u.remaining > 1 ? { ...counted, next_episode: { ...episode, properties: { ...episode.properties, done: true } } } : undefined
}

function watching(u: UpNextItem, episode: EpisodeEntity): Act {
  const heard = u.item.type === "podcast"
  const name = episodeCode(u, episode) || episode.title
  const next = afterwards(u, episode)
  const mark = (done: boolean, signal: AbortSignal) =>
    unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id: episode.id } }, body: { done }, signal }))
  return {
    upNext: (list) => (next ? withUpNext(list, next) : withoutUpNext(list, u.item.id)),
    ask: async (signal) => [await mark(true, signal)],
    failed: `${name} isn't marked ${heard ? "listened" : "watched"}`,
    said: () => (heard ? `Listened: ${name}` : `Watched ${name}`),
    undo: () => ({
      upNext: (list) => withUpNext(list, u),
      ask: async (signal) => {
        const episode = await mark(false, signal)
        const begun = u.watched === 0 && u.item.properties.status === "in_progress"
        return begun ? [episode, await setStatus(u.item.id, "in_progress", signal)] : [episode]
      },
      failed: `${name} is still marked ${heard ? "listened" : "watched"}`,
    }),
  }
}

function marking(item: TitleEntity, status: TitleStatus, u?: UpNextItem): Act {
  const verb = status === "done" ? kindInfo(item.type).doneVerb : statusLabel(status, item.type)
  const to = (status: TitleStatus | null) => async (signal: AbortSignal) => {
    await saveFirst(item.id)
    return [await setStatus(item.id, status, signal)]
  }
  return {
    guess: [withStatus(item, status)],
    ask: to(status),
    failed: `${named(item)} isn't marked ${verb.toLowerCase()}`,
    said: () => `${verb}: ${named(item)}`,
    undo: () => ({
      guess: [item],
      upNext: u && ((list) => withUpNext(list, u)),
      ask: to(item.properties.status ?? null),
      failed: `${named(item)} is still marked ${verb.toLowerCase()}`,
    }),
  }
}

function withStatus(item: TitleEntity, status: TitleStatus): TitleEntity {
  switch (item.type) {
    case "movie":
      return { ...item, properties: { ...item.properties, status } }
    case "show":
      return { ...item, properties: { ...item.properties, status } }
    case "book":
      return { ...item, properties: { ...item.properties, status } }
    case "game":
      return { ...item, properties: { ...item.properties, status } }
    case "podcast":
      return { ...item, properties: { ...item.properties, status } }
    case "article":
      return { ...item, properties: { ...item.properties, status } }
  }
}

function turning(book: BookEntity, page: number, back = false): Act {
  const was = book.properties.current_page ?? 0
  return {
    guess: [{ ...book, properties: { ...book.properties, current_page: page } }],
    ask: async (signal) => {
      await saveFirst(book.id)
      const params = { path: { id: book.id } }
      return [await unwrap(api.PATCH("/api/v1/entities/{id}", { params, body: { properties: { current_page: page } }, signal }))]
    },
    failed: `The page of ${named(book)} wasn't saved`,
    said: back ? undefined : () => `${named(book)}: page ${page}`,
    undo: back ? undefined : () => turning(book, was, true),
  }
}

export function useTitleActs() {
  const act = useAct()
  return useMemo(
    () => ({
      watched: (u: UpNextItem, episode: EpisodeEntity) => act(watching(u, episode)),
      finish: (item: TitleEntity, u?: UpNextItem) => act(marking(item, "done", u)),
      mark: (item: TitleEntity, status: TitleStatus) => act(marking(item, status)),
      turnTo: (book: BookEntity, page: number) => act(turning(book, page)),
    }),
    [act],
  )
}
