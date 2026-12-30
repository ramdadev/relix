import { CopyButton } from "@/components/copy-button"
import { ScrollArea } from "@/components/ui/scroll-area"
import { t } from "@/i18n"
import { cn } from "@/lib/utils"

// Coloring or drawing more than this makes the page slow.
const MAX_COLORED = 50_000
const MAX_SHOWN = 200_000

const JSON_TOKEN =
  /("(?:\\.|[^"\\])*")(\s*:)?|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g

function colorJson(text: string) {
  const parts: React.ReactNode[] = []
  let end = 0
  for (const match of text.matchAll(JSON_TOKEN)) {
    const [token, string, colon] = match
    parts.push(text.slice(end, match.index))
    parts.push(
      <span
        key={match.index}
        className={
          colon
            ? "text-tone-1-ink"
            : string
              ? "text-tone-3-ink"
              : "text-tone-2-ink"
        }
      >
        {token}
      </span>
    )
    end = match.index + token.length
  }
  parts.push(text.slice(end))
  return parts
}

export function CodeBlock({
  code,
  json = false,
  label,
  className,
}: {
  code: string
  json?: boolean
  /** Names the code for the copy button, such as "response". */
  label: string
  className?: string
}) {
  const shown = code.slice(0, MAX_SHOWN)
  return (
    <div className="relative rounded-sm border bg-muted/50">
      <ScrollArea className={cn("flex max-h-112 flex-col", className)}>
        <div className="p-3 pr-12 font-mono text-xs leading-relaxed wrap-anywhere whitespace-pre-wrap">
          {json && shown.length <= MAX_COLORED ? colorJson(shown) : shown}
          {shown.length < code.length &&
            "\n\n" +
              t("… Too long to show in full. Copy it to get everything.")}
        </div>
      </ScrollArea>
      <div className="absolute top-1.5 right-2.5 rounded-sm bg-card">
        <CopyButton value={code} label={t("Copy {name}", { name: label })} />
      </div>
    </div>
  )
}
