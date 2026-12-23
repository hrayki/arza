import { useMemo } from "react"
import { api, unwrap } from "@/api/client"
import type { BookEntity, Entity, EpisodeEntity, TitleEntity, TitleStatus, UpNextItem } from "@/api/schema"
import { useAct, type Act } from "@/features/home/acting"
import { withoutUpNext, withUpNext } from "@/features/home/shown"
import { saveFirst } from "@/lib/editing"
import { plural } from "@/lib/utils"
import { statusLabel } from "./api"
import { kindInfo } from "./kinds"

const named = ({ title }: { title: string }) => `“${title || "Untitled"}”`

export function episodeCode({ item }: UpNextItem, { properties: { season = 0, number = 0 } }: EpisodeEntity) {
  return item.type === "show" && season > 0 ? `S${season}E${number}` : ""
}

type Standing = { status: TitleStatus | null; finished_on?: string | null }

const setStanding = async (id: string, properties: Standing, signal: AbortSignal) =>
  unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id } }, body: { properties }, signal }))

const standingOf = ({ properties: { status, finished_on } }: TitleEntity): Standing => ({
  status: status ?? null,
  finished_on: finished_on ?? null,
})

const setDone = (id: string, done: boolean, signal: AbortSignal) =>
  unwrap(api.POST("/api/v1/episodes/{id}/done", { params: { path: { id } }, body: { done }, signal }))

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
  return {
    upNext: (list) => (next ? withUpNext(list, next) : withoutUpNext(list, u.item.id)),
    ask: async (signal) => [await setDone(episode.id, true, signal)],
    failed: `${name} isn't marked ${heard ? "listened" : "watched"}`,
    said: () => (heard ? `Listened: ${name}` : `Watched ${name}`),
    undo: () => ({
      upNext: (list) => withUpNext(list, u),
      ask: async (signal) => {
        const unseen = await setDone(episode.id, false, signal)
        const begun = u.watched === 0 && u.item.properties.status === "in_progress"
        return begun ? [unseen, await setStanding(u.item.id, standingOf(u.item), signal)] : [unseen]
      },
      failed: `${name} is still marked ${heard ? "listened" : "watched"}`,
    }),
  }
}

function watchingAll(show: TitleEntity, episodes: EpisodeEntity[]): Act {
  const each = async (done: boolean, signal: AbortSignal) => {
    const marked: Entity[] = []
    for (const { id } of episodes) marked.push(await setDone(id, done, signal))
    return marked
  }
  return {
    ask: (signal) => each(true, signal),
    failed: "Not every episode is marked watched",
    said: () => `Marked ${plural(episodes.length, "episode")} watched`,
    undo: () => ({
      ask: async (signal) => [...(await each(false, signal)), await setStanding(show.id, standingOf(show), signal)],
      failed: "Some episodes are still marked watched",
    }),
  }
}

function marking(item: TitleEntity, status: TitleStatus, u?: UpNextItem): Act {
  const verb = status === "done" ? kindInfo(item.type).doneVerb : statusLabel(status, item.type)
  const to = (standing: Standing) => async (signal: AbortSignal) => {
    await saveFirst(item.id)
    return [await setStanding(item.id, standing, signal)]
  }
  return {
    guess: [withStatus(item, status)],
    ask: to({ status }),
    failed: `${named(item)} isn't marked ${verb.toLowerCase()}`,
    said: () => `${verb}: ${named(item)}`,
    undo: () => ({
      guess: [item],
      upNext: u && ((list) => withUpNext(list, u)),
      ask: to(standingOf(item)),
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
      watchedAll: (show: TitleEntity, episodes: EpisodeEntity[]) => act(watchingAll(show, episodes)),
      finish: (item: TitleEntity, u?: UpNextItem) => act(marking(item, "done", u)),
      mark: (item: TitleEntity, status: TitleStatus) => act(marking(item, status)),
      turnTo: (book: BookEntity, page: number) => act(turning(book, page)),
    }),
    [act],
  )
}
