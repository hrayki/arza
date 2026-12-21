import { expect, test } from "vitest"
import { safeNext } from "./use-auth-config"

test.each(["/notes/1?focus=title", "/oauth/authorize?client_id=a&redirect_uri=https%3A%2F%2Fexample.com"])(
  "signing in goes on to %s",
  (next) => {
    expect(safeNext(next)).toBe(next)
  },
)

test.each([undefined, "", "notes", "https://evil.test", "//evil.test", "/\\evil.test", "/\t/evil.test", "/a b", "javascript:alert(1)"])(
  "signing in never leaves Arza for %j",
  (next) => {
    expect(safeNext(next)).toBe("/calendar")
  },
)
