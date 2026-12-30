import { Fragment, createElement, type ReactNode } from "react"

import type messagesId from "@/i18n/id"

/**
 * The English text is the key, and the Indonesian file lists every key. A
 * language that misses one shows the English text. See docs/dashboard.md.
 */
export type MessageKey = keyof typeof messagesId

/** One text, or one per plural form for languages that have them. */
export type Message =
  string | ({ other: string } & Partial<Record<Intl.LDMLPluralRule, string>>)

export type Messages = Partial<Record<MessageKey, Message>>

/** Each language by its own name, with the file that holds its texts. */
const LANGUAGES = {
  en: { name: "English", load: () => import("@/i18n/en") },
  id: { name: "Bahasa Indonesia", load: () => import("@/i18n/id") },
} satisfies Record<
  string,
  { name: string; load: () => Promise<{ default: Messages }> }
>

export type Language = keyof typeof LANGUAGES

export const languages = Object.entries(LANGUAGES).map(([value, { name }]) => ({
  value: value as Language,
  name,
}))

const STORAGE_KEY = "relix_language"

const isLanguage = (value: string | null): value is Language =>
  value !== null && Object.hasOwn(LANGUAGES, value)

function detectLanguage(): Language {
  const saved = localStorage.getItem(STORAGE_KEY)
  if (isLanguage(saved)) return saved
  return (
    navigator.languages
      .map((locale) => locale.split("-")[0])
      .find((code) => isLanguage(code)) ?? "en"
  )
}

export const language = detectLanguage()

/** Keeps the browser's region, such as en-GB, when it fits the language. */
export const locale =
  navigator.languages.find((item) => item.split("-")[0] === language) ??
  language

document.documentElement.lang = language

// Everything that imports this module waits here, so texts can also be
// looked up in constants. The page still opens, in English, if it fails.
const messages: Partial<Record<string, Message>> = await LANGUAGES[language]
  .load()
  .then((file) => file.default)
  .catch(() => ({}))

const plurals = new Intl.PluralRules(language)

export const numberFormat = new Intl.NumberFormat(locale)

/** Reloads, because texts are looked up only once. */
export function setLanguage(next: Language) {
  if (next === language) return
  localStorage.setItem(STORAGE_KEY, next)
  window.location.reload()
}

type Values = Record<string, string | number>

function lookUp(key: string, count?: string | number) {
  const message = messages[key] ?? key
  if (typeof message === "string") return message
  return message[plurals.select(Number(count))] ?? message.other
}

const show = (value: string | number) =>
  typeof value === "number" ? numberFormat.format(value) : value

/**
 * Translates a text and fills in its {names}. Numbers are formatted, and one
 * called `count` also picks the plural form.
 */
export function t(key: MessageKey, values: Values = {}) {
  return lookUp(key, values.count).replace(
    /\{(\w+)\}/g,
    (match, name: string) => (name in values ? show(values[name]) : match)
  )
}

/** Like `t`, for texts with a link or another element inside. */
export function tx(key: MessageKey, values: Record<string, ReactNode>) {
  return lookUp(key)
    .split(/\{(\w+)\}/)
    .map((part, index) =>
      createElement(Fragment, { key: index }, index % 2 ? values[part] : part)
    )
}

/** Translates what the server says, when it is one of the known messages. */
export const translateError = (message: string) => lookUp(message)
