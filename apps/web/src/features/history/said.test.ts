import { expect, test } from "vitest"
import type { Activity } from "@/api/schema"
import examples from "../../../../../testdata/activity.json"
import { sayActivity } from "./said"

test.each(examples)("what changed reads “$says”", ({ says, of }) => {
  expect(sayActivity(of as Activity)).toBe(says)
})
