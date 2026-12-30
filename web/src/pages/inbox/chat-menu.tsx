import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  EllipsisVerticalIcon,
  PinIcon,
  PinOffIcon,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { t } from "@/i18n"
import { refreshChats } from "@/lib/chats"
import { useAction, useDeviceApi } from "@/lib/queries"
import type { Chat } from "@/lib/types"

type Change = { pinned: boolean } | { archived: boolean }

const done = (change: Change) =>
  "pinned" in change
    ? change.pinned
      ? t("Chat pinned")
      : t("Chat unpinned")
    : change.archived
      ? t("Chat archived")
      : t("Chat taken out of the archive")

/** Pins or archives a chat, also on the phone. */
export function ChatMenu({
  deviceId,
  chat: { chat, pinned, archived },
  size = "icon-sm",
}: {
  deviceId: string
  chat: Chat
  size?: "icon-sm" | "icon-xs"
}) {
  const device = useDeviceApi(deviceId)
  const change = useAction(
    (change: Change) => device.updateChat(chat, change),
    {
      success: (_, change) => done(change),
      onSuccess: () => refreshChats(deviceId),
    }
  )

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size={size}
            disabled={change.isPending}
            aria-label={t("Pin or archive")}
            title={t("Pin or archive")}
          />
        }
      >
        <EllipsisVerticalIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-44">
        <DropdownMenuGroup>
          {!archived && (
            <DropdownMenuItem
              onClick={() => change.mutate({ pinned: !pinned })}
            >
              {pinned ? <PinOffIcon /> : <PinIcon />}
              {pinned ? t("Unpin chat") : t("Pin chat")}
            </DropdownMenuItem>
          )}
          <DropdownMenuItem
            onClick={() => change.mutate({ archived: !archived })}
          >
            {archived ? <ArchiveRestoreIcon /> : <ArchiveIcon />}
            {archived ? t("Take out of the archive") : t("Archive chat")}
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
