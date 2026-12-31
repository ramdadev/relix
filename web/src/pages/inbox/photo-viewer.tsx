import { DownloadIcon, XIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog"
import { t } from "@/i18n"
import { formatDateTime, formatPhone } from "@/lib/format"
import { nameMentions } from "@/lib/mentions"
import type { ChatMessage } from "@/lib/types"
import { cn } from "@/lib/utils"

/** A photo from a chat, as large as the screen allows. */
export function PhotoViewer({
  url,
  message,
  open,
  onOpenChange,
}: {
  url: string
  message: ChatMessage
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const caption = nameMentions(message.text ?? "", message.mentions)
  const extension = message.media_mime?.match(/^image\/(\w+)/)?.[1] ?? "jpeg"

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="flex w-max min-w-72 flex-col gap-3 overflow-hidden p-3 sm:max-w-[calc(100%-2rem)]"
      >
        <div className="flex items-center gap-1">
          <div className="mr-auto min-w-0">
            <DialogTitle className="truncate">
              {message.from_me
                ? t("You")
                : message.sender_name || formatPhone(message.sender)}
            </DialogTitle>
            <DialogDescription className="text-xs">
              {formatDateTime(message.time)}
            </DialogDescription>
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("Download photo")}
            title={t("Download photo")}
            nativeButton={false}
            render={
              <a
                href={url}
                download={`${message.id}.${extension.replace("jpeg", "jpg")}`}
              />
            }
          >
            <DownloadIcon />
          </Button>
          <DialogClose
            render={
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("Close")}
                title={t("Close")}
              />
            }
          >
            <XIcon />
          </DialogClose>
        </div>
        <img
          src={url}
          alt={caption || t("Photo")}
          className={cn(
            "mx-auto max-w-full rounded-lg object-contain",
            // Leaves room for the bar above, and for the text below.
            caption
              ? "max-h-[calc(100dvh-13.5rem)]"
              : "max-h-[calc(100dvh-7.5rem)]"
          )}
        />
        {caption && (
          // As wide as the photo, however long the text is.
          <p className="max-h-24 w-0 min-w-full shrink-0 overflow-y-auto wrap-anywhere whitespace-pre-wrap">
            {caption}
          </p>
        )}
      </DialogContent>
    </Dialog>
  )
}
