import type { ChatMessage } from "@/lib/types"

const MENTION = /(?<![\p{L}\p{N}_@./-])@(\d{5,20})(?![\p{L}\p{N}_])/gu

type Names = ChatMessage["mentions"]

/** Splits a text at the people tagged in it. WhatsApp only sends their number or a hidden ID. */
export function splitMentions(text: string, names: Names) {
  const parts: { text: string; tagged?: boolean }[] = []
  let at = 0
  for (const { 0: match, 1: user, index } of text.matchAll(MENTION)) {
    const name = names?.[user]
    if (!name) continue
    if (index > at) parts.push({ text: text.slice(at, index) })
    parts.push({ text: `@${name}`, tagged: true })
    at = index + match.length
  }
  if (at < text.length) parts.push({ text: text.slice(at) })
  return parts
}

/** The text with names in place of numbers. */
export const nameMentions = (text: string, names: Names) =>
  splitMentions(text, names)
    .map((part) => part.text)
    .join("")
