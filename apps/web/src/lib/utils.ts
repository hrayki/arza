import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export const plural = (n: number, one: string, more = one + "s") => `${n.toLocaleString()} ${n === 1 ? one : more}`
