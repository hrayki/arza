import type { QueryClient } from "@tanstack/react-query"
import { api, ApiError, unwrap } from "@/api/client"
import { listAll } from "@/api/items"
import { refresh } from "@/api/keys"
import type { Entity } from "@/api/schema"
import { uploadFile } from "@/lib/upload"
import type { Attached } from "./attach"

const folderName = "From notes"

let folder: Promise<string> | undefined
let running = 0

const findFolder = async () => {
  const top = (await listAll(["file_folder"], { root_only: true })).find((f) => f.title === folderName)
  return (top ?? (await unwrap(api.POST("/api/v1/entities", { body: { type: "file_folder", title: folderName } })))).id
}

function ownFolder() {
  folder ??= findFolder().catch((err: unknown) => {
    folder = undefined
    throw err
  })
  return folder
}

const warn = (e: BeforeUnloadEvent) => e.preventDefault()

function busy(by: 1 | -1) {
  running += by
  if (running === 1 && by === 1) window.addEventListener("beforeunload", warn)
  if (running === 0) window.removeEventListener("beforeunload", warn)
}

const two = (n: number) => String(n).padStart(2, "0")

function named(file: File): File {
  if (file.name && !/^image\.\w+$/i.test(file.name)) return file
  const now = new Date()
  const day = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map(two).join("-")
  const time = [now.getHours(), now.getMinutes(), now.getSeconds()].map(two).join(".")
  const type = file.name.split(".").pop() || file.type.split("/")[1] || "png"
  return new File([file], `Pasted ${day} ${time}.${type}`, { type: file.type })
}

export async function uploadFor(
  qc: QueryClient,
  item: Entity | undefined,
  picked: File,
  onProgress: (fraction: number) => void,
): Promise<Attached> {
  busy(1)
  try {
    const file = named(picked)
    const send = async () => uploadFile(file, { folder: await ownFolder(), onProgress })
    const { entity, duplicate } = await send().catch((err: unknown) => {
      if (!(err instanceof ApiError) || err.status !== 404) throw err
      folder = undefined
      return send()
    })
    if (item?.locked && !duplicate)
      await unwrap(api.PATCH("/api/v1/entities/{id}", { params: { path: { id: entity.id } }, body: { locked: true } }))
    refresh(qc, "file")
    return { id: entity.id, title: entity.title, picture: entity.type === "file" && entity.metadata.kind === "image" }
  } finally {
    busy(-1)
  }
}
