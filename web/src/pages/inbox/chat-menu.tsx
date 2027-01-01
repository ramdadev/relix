import {
  ArchiveIcon,
  ArchiveRestoreIcon,
  EllipsisVerticalIcon,
  PinIcon,
  PinOffIcon,
  Trash2Icon,
} from "lucide-react"
import { useState } from "react"
import { useNavigate, useParams } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { t } from "@/i18n"
import { refreshChats, threadKey } from "@/lib/chats"
import { devicePath } from "@/lib/current-device"
import { clearDraft } from "@/lib/drafts"
import { isGroupJid } from "@/lib/format"
import { queryClient, useAction, useDeviceApi } from "@/lib/queries"
import type { Chat } from "@/lib/types"
import { useChatName } from "@/lib/use-chat-name"

type Change = { pinned: boolean } | { archived: boolean }

const done = (change: Change) =>
  "pinned" in change
    ? change.pinned
      ? t("Chat pinned")
      : t("Chat unpinned")
    : change.archived
      ? t("Chat archived")
      : t("Chat taken out of the archive")

/** Pins, archives or deletes a chat, also on the phone. */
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
  const name = useChatName(deviceId)(chat)
  const navigate = useNavigate()
  const { chat: openChat } = useParams()
  const [deleting, setDeleting] = useState(false)
  const change = useAction(
    (change: Change) => device.updateChat(chat, change),
    {
      success: (_, change) => done(change),
      onSuccess: () => refreshChats(deviceId),
    }
  )
  const remove = useAction(() => device.deleteChat(chat), {
    success: t("Chat deleted"),
    onSuccess: () => {
      clearDraft(deviceId, chat)
      if (openChat === chat) navigate(devicePath(deviceId), { replace: true })
      queryClient.removeQueries({ queryKey: threadKey(deviceId, chat) })
      refreshChats(deviceId)
    },
  })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size={size}
              disabled={change.isPending}
              aria-label={t("Chat options")}
              title={t("Chat options")}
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
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem
              variant="destructive"
              onClick={() => setDeleting(true)}
            >
              <Trash2Icon />
              {t("Delete chat")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={t("Delete the chat with {name}?", { name })}
        description={
          isGroupJid(chat)
            ? t(
                "All messages disappear from Relix and from your own WhatsApp. You stay in the group, and the other members keep their messages. This can't be undone."
              )
            : t(
                "All messages disappear from Relix and from your own WhatsApp. The other person keeps theirs. This can't be undone."
              )
        }
        action={t("Delete chat")}
        onConfirm={() => remove.mutateAsync()}
      />
    </>
  )
}
