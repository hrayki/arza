import { describe, expect, test } from "vitest"
import examples from "../../../../testdata/dates.json"
import { dayInWords, dayName, daysAgo, daysInWords, fullDay, moment, momentInWords, shortDay } from "./dates"
import { plural } from "./utils"

const now = new Date(examples.now)

describe("dates and counts read the same as on Android", () => {
  test.each(examples.days)("the day $of", ({ of, ...says }) => {
    expect({
      short: shortDay(of, now),
      full: fullDay(of, now),
      name: dayName(of, now),
      words: dayInWords(of, now),
      ago: daysAgo(of, now),
    }).toEqual(says)
  })

  test.each(examples.moments)("the moment $of", ({ of, ...says }) => {
    expect({ moment: moment(of, now), words: momentInWords(of, now) }).toEqual(says)
  })

  test.each(examples.spans)("from $from to $to", ({ from, to, says }) => {
    expect(daysInWords(new Date(`${from}T00:00:00`), new Date(`${to}T00:00:00`))).toBe(says)
  })

  test.each(examples.counts)("$of of them", ({ of, one, says }) => {
    expect(plural(of, one)).toBe(says)
  })
})
