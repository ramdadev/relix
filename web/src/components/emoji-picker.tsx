import { useQuery } from "@tanstack/react-query"
import { SmileIcon } from "lucide-react"
import { useState } from "react"

import emojiUrl from "@/assets/emoji.json?url"
import { QueryState } from "@/components/query-state"
import { SearchField } from "@/components/search-field"
import { Button } from "@/components/ui/button"
import { InputGroupButton } from "@/components/ui/input-group"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { ScrollArea } from "@/components/ui/scroll-area"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { language, t } from "@/i18n"

/** The emoji, its English and Indonesian name, words to find it by, and its five skin tones. */
type Emoji = [string, string, string, string, string[]?]

/** In the order of the file, which scripts/emoji.mjs makes. */
const GROUPS = [
  { icon: "😀", label: t("Smileys") },
  { icon: "👋", label: t("People and gestures") },
  { icon: "🐻", label: t("Animals and nature") },
  { icon: "🍔", label: t("Food and drinks") },
  { icon: "🚗", label: t("Travel and places") },
  { icon: "⚽", label: t("Activities") },
  { icon: "💡", label: t("Objects") },
  { icon: "❤️", label: t("Symbols") },
  { icon: "🏁", label: t("Flags") },
]
const RECENT = "recent"
const TONES = ["✋", "✋🏻", "✋🏼", "✋🏽", "✋🏾", "✋🏿"]
const COLUMNS = 8
const MAX_RECENT = 32
const MAX_FOUND = 120

const RECENT_KEY = "relix_emoji_recent"
const TONE_KEY = "relix_emoji_tone"

function loadRecent(): string[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? "[]")
    return Array.isArray(saved) ? saved.map(String) : []
  } catch {
    return []
  }
}

const loadTone = () => {
  const tone = Number(localStorage.getItem(TONE_KEY))
  return tone in TONES ? tone : 0
}

async function loadEmoji(): Promise<Emoji[][]> {
  const response = await fetch(emojiUrl)
  if (!response.ok) throw new Error(t("The emoji couldn't be loaded."))
  return response.json()
}

/** Every typed word has to start a word of the emoji. Names come before other words. */
function findEmoji(groups: Emoji[][], term: string) {
  const words = term.toLowerCase().split(/\s+/).filter(Boolean)
  const starts = (text: string) => {
    const padded = ` ${text.toLowerCase().replace(/[:,()-]/g, " ")}`
    return words.every((word) => padded.includes(` ${word}`))
  }
  const all = groups.flat()
  const named = all.filter(([, en, id]) => starts(en) || starts(id))
  const isNamed = new Set(named)
  const tagged = all.filter(
    (emoji) =>
      !isNamed.has(emoji) && starts(`${emoji[1]} ${emoji[2]} ${emoji[3]}`)
  )
  return [...named, ...tagged].slice(0, MAX_FOUND)
}

/** A button that opens all emoji. It stays open, so several can be picked. */
export function EmojiPicker({
  anchor,
  onPick,
  onClose,
}: {
  /** What it opens above, so the text being written stays in view. */
  anchor: React.RefObject<HTMLElement | null>
  onPick: (emoji: string) => void
  onClose: () => void
}) {
  return (
    <Popover
      onOpenChangeComplete={(isOpen) => {
        if (!isOpen) onClose()
      }}
    >
      <PopoverTrigger
        render={
          <InputGroupButton
            size="icon-sm"
            aria-label={t("Emoji")}
            title={t("Emoji")}
          />
        }
      >
        <SmileIcon />
      </PopoverTrigger>
      <PopoverContent
        anchor={anchor}
        side="top"
        align="start"
        className="w-84 max-w-[calc(100vw-1rem)] gap-2 p-2"
      >
        <EmojiPanel onPick={onPick} />
      </PopoverContent>
    </Popover>
  )
}

function EmojiPanel({ onPick }: { onPick: (emoji: string) => void }) {
  const groups = useQuery({
    queryKey: ["emoji"],
    queryFn: loadEmoji,
    staleTime: Infinity,
    gcTime: Infinity,
  })
  // Read once, so the emoji don't move while you pick some.
  const [recent] = useState(loadRecent)
  const [group, setGroup] = useState(recent.length ? RECENT : "0")
  const [tone, setTone] = useState(loadTone)
  const [search, setSearch] = useState("")

  function pick(emoji: string) {
    const next = [emoji, ...loadRecent().filter((item) => item !== emoji)]
    localStorage.setItem(RECENT_KEY, JSON.stringify(next.slice(0, MAX_RECENT)))
    onPick(emoji)
  }

  const data = groups.data ?? []
  const shown = search.trim()
    ? findEmoji(data, search)
    : group === RECENT
      ? recent.map((emoji): Emoji => {
          const known = data
            .flat()
            .find(
              ([plain, , , , tones]) =>
                plain === emoji || tones?.includes(emoji)
            )
          // Without tones, because these are sent the way they were picked.
          return [emoji, known?.[1] ?? "", known?.[2] ?? "", ""]
        })
      : (data[Number(group)] ?? [])

  const tabs = [
    ...(recent.length
      ? [{ value: RECENT, icon: "🕘", label: t("Recently used") }]
      : []),
    ...GROUPS.map((item, index) => ({ ...item, value: String(index) })),
  ]

  return (
    <>
      <SearchField
        label={t("Search emoji")}
        value={search}
        onChange={setSearch}
      />
      <ToggleGroup
        aria-label={t("Emoji groups")}
        className="w-full justify-between gap-0"
        value={search.trim() ? [] : [group]}
        onValueChange={([value]) => {
          setSearch("")
          if (value) setGroup(value)
        }}
      >
        {tabs.map(({ value, icon, label }) => (
          <ToggleGroupItem
            key={value}
            value={value}
            size="sm"
            aria-label={label}
            title={label}
            className="min-w-0 flex-1 px-0 text-base aria-pressed:bg-primary/15"
          >
            {icon}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      {/* One height for all groups, so the tabs stay where they are. */}
      <div className="flex h-75 flex-col gap-2">
        <ScrollArea key={search.trim() || group} className="min-h-0 flex-1">
          <QueryState query={groups} rows={5}>
            {() =>
              shown.length ? (
                <EmojiGrid items={shown} tone={tone} onPick={pick} />
              ) : (
                <p className="p-6 text-center text-muted-foreground">
                  {t("No emoji found.")}
                </p>
              )
            }
          </QueryState>
        </ScrollArea>
        {shown.some(([, , , , tones]) => tones?.length) && (
          <div className="flex items-center justify-between border-t pt-2">
            <span className="text-xs text-muted-foreground">
              {t("Skin tone")}
            </span>
            <ToggleGroup
              aria-label={t("Skin tone")}
              className="gap-0"
              value={[String(tone)]}
              onValueChange={([value]) => {
                if (!value) return
                setTone(Number(value))
                localStorage.setItem(TONE_KEY, value)
              }}
            >
              {TONES.map((hand, index) => (
                <ToggleGroupItem
                  key={hand}
                  value={String(index)}
                  size="sm"
                  aria-label={t("Skin tone {number}", { number: index + 1 })}
                  className="px-1.5 aria-pressed:bg-primary/15"
                >
                  {hand}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </div>
        )}
      </div>
    </>
  )
}

const STEPS: Record<string, number> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -COLUMNS,
  ArrowDown: COLUMNS,
}

function EmojiGrid({
  items,
  tone,
  onPick,
}: {
  items: Emoji[]
  tone: number
  onPick: (emoji: string) => void
}) {
  return (
    <div
      className="grid grid-cols-8 pr-2.5"
      onKeyDown={(event) => {
        const step = STEPS[event.key]
        if (!step) return
        event.preventDefault()
        const buttons = [...event.currentTarget.children] as HTMLElement[]
        const at = buttons.indexOf(event.target as HTMLElement)
        buttons[at + step]?.focus()
      }}
    >
      {items.map(([plain, en, id, , tones], index) => {
        const emoji = (tone > 0 && tones?.[tone - 1]) || plain
        const name = language === "id" ? id : en
        return (
          <Button
            key={plain}
            type="button"
            variant="ghost"
            // One stop for Tab; the arrow keys go through the rest.
            tabIndex={index === 0 ? 0 : -1}
            aria-label={name || emoji}
            title={name}
            className="h-9 w-full p-0 text-xl font-normal"
            onClick={() => onPick(emoji)}
          >
            {emoji}
          </Button>
        )
      })}
    </div>
  )
}
