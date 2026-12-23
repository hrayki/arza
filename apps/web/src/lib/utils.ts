import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

const numbers = new Intl.NumberFormat("en")

export const counted = (n: number) => numbers.format(n)

export const plural = (n: number, one: string, more = one + "s") => `${counted(n)} ${n === 1 ? one : more}`
