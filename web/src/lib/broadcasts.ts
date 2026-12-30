import { t } from "@/i18n"
import { parseCsv } from "@/lib/csv"
import {
  normalizeRecipient,
  parsePhoneList,
  recipientError,
} from "@/lib/format"
import type { BroadcastPerson } from "@/lib/types"

/** The server refuses longer lists. */
export const MAX_RECIPIENTS = 10_000

const TAG = /\{([^{}\n]+)\}/g

const tagName = (tag: string) => tag.trim().toLowerCase()

/** Fills in the {tags} of a message, the way the server does. */
export function fillIn(message: string, values: Record<string, string> = {}) {
  const byName = new Map(
    Object.entries(values).map(([name, value]) => [tagName(name), value])
  )
  return message.replace(TAG, (tag, name: string) => {
    return byName.get(tagName(name)) ?? tag
  })
}

/** The tags that people have no value for, and the columns that the message uses. */
export function checkTags(message: string, columns: string[]) {
  const tags = [...message.matchAll(TAG)].map((match) => match[1])
  const used = new Set(tags.map(tagName))
  const known = new Set(columns.map(tagName))
  return {
    unknown: [...new Set(tags.filter((tag) => !known.has(tagName(tag))))],
    used: columns.filter((column) => used.has(tagName(column))),
  }
}

export type Sheet = { fileName: string; columns: string[]; rows: string[][] }

/** Numbers without their country code still count, so the column is found. */
const looksLikePhone = (cell: string) =>
  /^\d{8,15}$/.test(normalizeRecipient(cell))

export function readSheet(fileName: string, text: string): Sheet {
  const rows = parseCsv(text)
  const width = Math.max(0, ...rows.map((row) => row.length))
  const hasHeader = rows.length > 0 && !rows[0].some(looksLikePhone)
  const header = hasHeader ? rows[0] : []
  const columns: string[] = []
  for (let i = 0; i < width; i++) {
    const name =
      (header[i] ?? "").replace(/[{}\s]+/g, " ").trim() ||
      t("Column {number}", { number: i + 1 })
    const taken = columns.some((other) => tagName(other) === tagName(name))
    columns.push(taken ? `${name} ${i + 1}` : name)
  }
  return { fileName, columns, rows: hasHeader ? rows.slice(1) : rows }
}

/** The column with the most phone numbers. */
export function findPhoneColumn({ columns, rows }: Sheet) {
  const sample = rows.slice(0, 200)
  const counts = columns.map(
    (_, index) =>
      sample.filter((row) => looksLikePhone(row[index] ?? "")).length
  )
  return counts.indexOf(Math.max(...counts))
}

export type Audience = {
  people: BroadcastPerson[]
  /** What can't be used as a number, as it was written. */
  invalid: string[]
  /** How many numbers start with 0. */
  local: number
  /** How many messages go to a number that already gets one. */
  repeated: number
}

export function sheetAudience(
  { columns, rows }: Sheet,
  phoneColumn: number,
  countryCode: string
): Audience {
  const code = countryCode.replace(/\D/g, "")
  const people: BroadcastPerson[] = []
  const invalid: string[] = []
  let local = 0
  for (const row of rows) {
    const written = row[phoneColumn] ?? ""
    let phone = normalizeRecipient(written)
    if (phone.startsWith("0")) {
      local++
      if (code) phone = code + phone.slice(1)
    }
    if (recipientError(phone)) {
      invalid.push(written || t("(empty)"))
      continue
    }
    people.push({
      phone,
      values: Object.fromEntries(
        columns.map((column, index) => [column, row[index] ?? ""])
      ),
    })
  }
  const unique = new Set(people.map((person) => person.phone)).size
  return { people, invalid, local, repeated: people.length - unique }
}

export function listAudience(text: string): Audience {
  const { valid, invalid } = parsePhoneList(text)
  const people = valid.map((phone) => ({ phone }))
  return { people, invalid, local: 0, repeated: 0 }
}

/** How long a number of seconds is, roughly. */
export function roughDuration(seconds: number) {
  if (seconds < 60)
    return t("{count} seconds", { count: Math.max(Math.ceil(seconds), 1) })
  const minutes = Math.ceil(seconds / 60)
  if (minutes < 120) return t("{count} minutes", { count: minutes })
  return t("{count} hours", { count: Math.ceil(minutes / 60) })
}
