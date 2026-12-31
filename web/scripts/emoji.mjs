// Makes src/assets/emoji.json, the list behind the emoji button. Only needed for a new Unicode version:
//   npm install --no-save emojibase-data cldr-annotations-full cldr-annotations-derived-full
//   node scripts/emoji.mjs
// The English names come from emojibase (MIT), the Indonesian ones from Unicode CLDR (Unicode License).
import { readFileSync, writeFileSync } from "node:fs"
import { createRequire } from "node:module"
import { join } from "node:path"

/** Newer ones are missing from the fonts of many devices. */
const NEWEST = 16
const COMPONENTS = 2

const require = createRequire(join(process.cwd(), "package.json"))
const read = (path) => JSON.parse(readFileSync(require.resolve(path), "utf8"))
const plain = (emoji) => emoji.replaceAll("\uFE0F", "")

const names = {
  ...read(
    "cldr-annotations-derived-full/annotationsDerived/id/annotations.json"
  ).annotationsDerived.annotations,
  ...read("cldr-annotations-full/annotations/id/annotations.json").annotations
    .annotations,
}
const byEmoji = new Map(
  Object.entries(names).map(([emoji, name]) => [plain(emoji), name])
)

const groups = []
for (const item of read("emojibase-data/en/data.json").toSorted(
  (a, b) => a.order - b.order
)) {
  if (
    item.group === undefined ||
    item.group === COMPONENTS ||
    item.version > NEWEST
  )
    continue
  const local = byEmoji.get(plain(item.emoji))
  const words = new Set([...(item.tags ?? []), ...(local?.default ?? [])])
  // The same tone for everyone in the picture; mixed ones would need a menu of their own.
  const tones = (item.skins ?? [])
    .filter(({ tone }) => !Array.isArray(tone))
    .map(({ emoji }) => emoji)
  const entry = [
    item.emoji,
    item.label,
    local?.tts?.[0] ?? item.label,
    [...words].join(" ").toLowerCase(),
  ]
  if (tones.length === 5) entry.push(tones)
  ;(groups[item.group] ??= []).push(entry)
}

writeFileSync(
  join(import.meta.dirname, "../src/assets/emoji.json"),
  JSON.stringify(groups.filter(Boolean)) + "\n"
)
