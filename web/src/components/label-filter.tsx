import { LABEL_COLORS } from "@/components/chat-label"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import type { Label } from "@/lib/types"
import { cn } from "@/lib/utils"

/** Picks one label, or none. Shows nothing when there are no labels. */
export function LabelFilter({
  title,
  labels,
  value,
  onChange,
}: {
  title: string
  labels: Label[]
  value?: string
  onChange: (id?: string) => void
}) {
  if (labels.length === 0) return null
  return (
    <ToggleGroup
      aria-label={title}
      variant="outline"
      size="sm"
      spacing={1}
      className="max-h-20 flex-wrap overflow-y-auto"
      value={value ? [value] : []}
      onValueChange={([id]) => onChange(id)}
    >
      {labels.map((label) => (
        <ToggleGroupItem
          key={label.id}
          value={label.id}
          className={cn(
            "h-6 max-w-full min-w-0 border-transparent px-2 text-xs aria-pressed:ring-2 aria-pressed:ring-primary aria-pressed:ring-inset",
            LABEL_COLORS[label.color]
          )}
        >
          <span className="truncate">{label.name}</span>
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}
