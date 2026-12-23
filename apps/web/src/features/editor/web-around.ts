import { toast } from "sonner"
import { api, ApiError, unwrap } from "@/api/client"
import { searchItems } from "@/api/items"
import { previewUrl } from "@/features/files/api"
import { lookOf } from "@/lib/type-icon"
import type { Around } from "./around"

const enoughToSearch = 2
const mostOffered = 12

export const webAround = (openEntity: (id: string) => void): Around => ({
  async find(words) {
    const found =
      words.length >= enoughToSearch
        ? await searchItems(words, undefined, mostOffered)
        : await unwrap(api.GET("/api/v1/entities", { params: { query: { limit: mostOffered } } }))
    return found
      .filter((it) => it.type !== "folder" && it.type !== "file_folder" && it.title)
      .map(({ id, title, type }) => ({ id, title, kind: lookOf(type).name }))
  },
  async look(id) {
    try {
      const { entity } = await unwrap(api.GET("/api/v1/entities/{id}", { params: { path: { id } } }))
      return { title: entity.title || "Untitled", kind: lookOf(entity.type).name }
    } catch (err) {
      return err instanceof ApiError && err.status === 404 ? null : undefined
    }
  },
  picture: (id) => previewUrl({ id }),
  outside: (address) => address,
  copy: (words) =>
    void navigator.clipboard.writeText(words).then(
      () => toast.success("Copied"),
      () => toast.error("The browser didn’t let Arza copy it"),
    ),
  openEntity,
  openWeb: (address) => void window.open(address, "_blank", "noopener,noreferrer"),
  say: (problem) => void toast.error(problem),
})
