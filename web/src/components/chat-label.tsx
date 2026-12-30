import { Badge } from "@/components/ui/badge"
import { TONES } from "@/lib/tone"
import type { Label, LabelColor } from "@/lib/types"
import { cn } from "@/lib/utils"

export const LABEL_COLORS: Record<LabelColor, string> = {
  blue: TONES.blue,
  teal: TONES.teal,
  green: "bg-success text-success-foreground",
  yellow: "bg-warning text-warning-foreground",
  orange: TONES.orange,
  pink: TONES.rose,
  purple: TONES.violet,
  gray: "bg-secondary text-secondary-foreground",
}

export function ChatLabel({
  label,
  className,
}: {
  label: Pick<Label, "name" | "color">
  className?: string
}) {
  return (
    <Badge className={cn("max-w-full", LABEL_COLORS[label.color], className)}>
      <span className="truncate">{label.name}</span>
    </Badge>
  )
}

/** The labels of a chat; nothing when it has none. */
export function ChatLabels({ labels }: { labels: Label[] }) {
  if (labels.length === 0) return null
  return (
    <span className="flex max-w-full flex-wrap gap-1">
      {labels.map((label) => (
        <ChatLabel key={label.id} label={label} />
      ))}
    </span>
  )
}
