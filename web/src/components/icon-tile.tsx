import { TONES, type Tone } from "@/lib/tone"
import { cn } from "@/lib/utils"

export function IconTile({
  icon: Icon,
  tone,
}: {
  icon: React.ComponentType<{ className?: string }>
  tone?: Tone
}) {
  return (
    <div
      className={cn(
        "grid size-9 shrink-0 place-items-center rounded-sm",
        tone ? TONES[tone] : "bg-primary/10 text-primary"
      )}
    >
      <Icon className="size-4.5" />
    </div>
  )
}
