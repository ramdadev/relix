/** Endings that make a word without https:// or www. a web address, like in WhatsApp. */
const ENDINGS =
  "com|net|org|id|io|co|me|app|dev|ai|info|biz|shop|store|link|site|online|xyz|page|tv|gg|ly|my|sg|gov|edu"

const LINK = new RegExp(
  String.raw`(?<![\p{L}\p{N}_@./-])(?:https?://|www\.)[^\s<>"]+` +
    String.raw`|(?<![\p{L}\p{N}_@./-])(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:${ENDINGS})(?![\p{L}\p{N}_@-]|\.[\p{L}\p{N}])(?::\d+)?(?:[/?#][^\s<>"]*)?`,
  "giu"
)

/** Drops punctuation that belongs to the sentence, but keeps brackets opened in the address. */
function trimEnd(address: string) {
  for (;;) {
    const last = address.at(-1) ?? ""
    const opening = { ")": "(", "]": "[", "}": "{" }[last]
    const closes =
      opening && address.split(last).length > address.split(opening).length
    if (!closes && !/[.,!?;:'’”*_~…]/.test(last)) return address
    address = address.slice(0, -1)
  }
}

function toUrl(address: string) {
  try {
    const url = new URL(
      /^https?:\/\//i.test(address) ? address : `https://${address}`
    )
    return url.hostname.includes(".") || url.port ? url.href : undefined
  } catch {
    return undefined
  }
}

export type TextPart = { text: string; url?: string }

/**
 * Splits a text into plain parts and web addresses. With end, the text stops there,
 * or right after an address that would be cut in half.
 */
export function splitLinks(text: string, end = text.length): TextPart[] {
  const parts: TextPart[] = []
  let at = 0
  for (const match of text.matchAll(LINK)) {
    if (match.index >= end) break
    const address = trimEnd(match[0])
    const url = toUrl(address)
    if (!url) continue
    if (match.index > at) parts.push({ text: text.slice(at, match.index) })
    parts.push({ text: address, url })
    at = match.index + address.length
  }
  if (at < end) parts.push({ text: text.slice(at, end) })
  return parts
}
