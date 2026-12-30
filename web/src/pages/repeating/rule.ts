import { language, locale, t } from "@/i18n"
import type { RepeatRule } from "@/lib/types"

export const WEEKDAYS = [
  "monday",
  "tuesday",
  "wednesday",
  "thursday",
  "friday",
  "saturday",
  "sunday",
]

/** 5 January 2026 is a Monday. */
const monday = Date.UTC(2026, 0, 5)
const weekdayName = (style: "short" | "long") => {
  const format = new Intl.DateTimeFormat(language, {
    weekday: style,
    timeZone: "UTC",
  })
  return Object.fromEntries(
    WEEKDAYS.map((day, index) => [
      day,
      format.format(monday + index * 86_400_000),
    ])
  )
}

export const SHORT_DAYS = weekdayName("short")
export const LONG_DAYS = weekdayName("long")

export const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone

const listFormat = new Intl.ListFormat(language)
const endFormat = new Intl.DateTimeFormat(locale, {
  dateStyle: "medium",
  timeZone: "UTC",
})

/** Such as "Every Monday and Friday at 09:00". */
export function describeRule(rule: RepeatRule) {
  const { repeat, weekdays = [], day = 1, time, time_zone } = rule
  const text =
    repeat === "daily" || weekdays.length === 7
      ? t("Every day at {time}", { time })
      : repeat === "weekly"
        ? t("Every {days} at {time}", {
            days: listFormat.format(weekdays.map((name) => LONG_DAYS[name])),
            time,
          })
        : t("Every month on day {day} at {time}", { day, time })
  return time_zone === browserZone
    ? text
    : `${text} (${time_zone || t("server time")})`
}

/** When it stops, or undefined when it doesn't. */
export function describeEnd({ end_date, max_sent }: RepeatRule, sent: number) {
  const parts = [
    max_sent && t("{sent} of {total} sent", { sent, total: max_sent }),
    end_date &&
      t("until {date}", { date: endFormat.format(new Date(end_date)) }),
  ].filter(Boolean)
  return parts.join(" · ") || undefined
}
