import { jidUser } from "@/lib/format"

/** Soft tints with ink that stays readable in both themes. */
export const TONES = {
  blue: "bg-tone-1 text-tone-1-ink",
  orange: "bg-tone-2 text-tone-2-ink",
  teal: "bg-tone-3 text-tone-3-ink",
  violet: "bg-tone-4 text-tone-4-ink",
  rose: "bg-tone-5 text-tone-5-ink",
} as const

export type Tone = keyof typeof TONES

const TONE_CLASSES = Object.values(TONES)

/** Picks a color for a phone number or JID, the same one on every page. */
export function toneFor(jid: string) {
  let hash = 0
  for (const char of jidUser(jid)) {
    hash = (hash * 31 + char.charCodeAt(0)) >>> 0
  }
  return TONE_CLASSES[hash % TONE_CLASSES.length]
}
