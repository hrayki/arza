import archive from "icon:archive"
import arrowRight from "icon:arrow-right"
import bookOpen from "icon:book-open"
import calendarDays from "icon:calendar-days"
import check from "icon:check"
import chevronRight from "icon:chevron-right"
import circleCheck from "icon:circle-check"
import clapperboard from "icon:clapperboard"
import disc from "icon:disc-3"
import externalLink from "icon:external-link"
import file from "icon:file"
import fileText from "icon:file-text"
import folder from "icon:folder"
import folderOpen from "icon:folder-open"
import gamepad from "icon:gamepad-2"
import highlighter from "icon:highlighter"
import layers from "icon:layers"
import link from "icon:link-2"
import listMusic from "icon:list-music"
import listVideo from "icon:list-video"
import lock from "icon:lock"
import mic from "icon:mic"
import micVocal from "icon:mic-vocal"
import music from "icon:music"
import newspaper from "icon:newspaper"
import pencil from "icon:pencil"
import pin from "icon:pin"
import tv from "icon:tv"
import unlink from "icon:unlink"
import x from "icon:x"

const drawings: Record<string, [string, Record<string, string>][]> = {
  Archive: archive,
  ArrowRight: arrowRight,
  BookOpen: bookOpen,
  CalendarDays: calendarDays,
  Check: check,
  ChevronRight: chevronRight,
  CircleCheck: circleCheck,
  Clapperboard: clapperboard,
  Disc3: disc,
  ExternalLink: externalLink,
  File: file,
  FileText: fileText,
  Folder: folder,
  FolderOpen: folderOpen,
  Gamepad2: gamepad,
  Highlighter: highlighter,
  Layers: layers,
  Link2: link,
  ListMusic: listMusic,
  ListVideo: listVideo,
  Lock: lock,
  Mic: mic,
  MicVocal: micVocal,
  Music: music,
  Newspaper: newspaper,
  Pencil: pencil,
  Pin: pin,
  Tv: tv,
  Unlink: unlink,
  X: x,
}

const svg = "http://www.w3.org/2000/svg"

export function icon(name: string, color?: string): SVGElement {
  const el = document.createElementNS(svg, "svg")
  el.setAttribute("viewBox", "0 0 24 24")
  el.setAttribute("class", "icon")
  el.setAttribute("aria-hidden", "true")
  if (color) el.style.color = color
  for (const [shape, { key: _key, ...attributes }] of drawings[name] ?? drawings.File) {
    const part = document.createElementNS(svg, shape)
    for (const [attribute, value] of Object.entries(attributes)) part.setAttribute(attribute, String(value))
    el.append(part)
  }
  return el
}

type Child = Node | string | false | undefined

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className: string, ...children: Child[]): HTMLElementTagNameMap[K] {
  const made = document.createElement(tag)
  made.className = className
  made.append(...children.filter((child) => child !== false && child !== undefined))
  return made
}

export function button(className: string, press: () => void, ...children: Child[]) {
  const made = el("button", className, ...children)
  made.type = "button"
  made.addEventListener("click", press)
  return made
}
