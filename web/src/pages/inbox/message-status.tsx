import { CheckCheckIcon, CheckIcon } from "lucide-react"

import { t } from "@/i18n"
import type { ChatMessage } from "@/lib/types"
import { cn } from "@/lib/utils"

const LABELS = {
  sent: t("Sent"),
  delivered: t("Delivered"),
  read: t("Read"),
}

/** The ticks of a message from this number; nothing when its status isn't known. */
export function MessageStatus({
  status,
  onBubble = false,
}: {
  status: ChatMessage["status"]
  /** On the colored bubble, where blue needs a light background. */
  onBubble?: boolean
}) {
  if (!status) return null
  const Icon = status === "sent" ? CheckIcon : CheckCheckIcon
  return (
    <Icon
      role="img"
      aria-label={LABELS[status]}
      className={cn(
        "inline size-4 shrink-0",
        status !== "read"
          ? "opacity-70"
          : onBubble
            ? "w-5 rounded-[3px] bg-white px-0.5 text-sky-600"
            : "text-sky-600 dark:text-sky-400"
      )}
    />
  )
}
