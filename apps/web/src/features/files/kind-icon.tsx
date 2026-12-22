import { FileAudio, FileText, FileVideo, File as FileIcon, Image as ImageIcon } from "lucide-react"
import type { FileKind } from "@/api/schema"

export function KindIcon({ kind, className }: { kind?: FileKind; className?: string }) {
  const Icon =
    kind === "image"
      ? ImageIcon
      : kind === "video"
        ? FileVideo
        : kind === "audio"
          ? FileAudio
          : kind === "pdf" || kind === "document" || kind === "text"
            ? FileText
            : FileIcon
  return <Icon className={className} />
}

export const kindColor: Record<FileKind, string> = {
  image: "var(--chart-5)",
  pdf: "var(--chart-4)",
  document: "var(--chart-1)",
  video: "var(--chart-3)",
  audio: "var(--chart-2)",
  text: "var(--muted-foreground)",
  other: "var(--muted-foreground)",
}
