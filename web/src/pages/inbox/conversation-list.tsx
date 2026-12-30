import { InboxIcon, SquarePenIcon, UsersIcon } from "lucide-react"
import { useState } from "react"
import { Link, useNavigate } from "react-router"

import { ChatLabels, LABEL_COLORS } from "@/components/chat-label"
import { SearchField } from "@/components/search-field"
import { ScrollArea } from "@/components/ui/scroll-area"
import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState, QueryState } from "@/components/query-state"
import { RecipientField } from "@/components/recipient-field"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { FieldGroup } from "@/components/ui/field"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { useChats } from "@/lib/chats"
import { devicePath } from "@/lib/current-device"
import {
  formatWhen,
  isGroupJid,
  normalizeRecipient,
  recipientError,
  toJid,
} from "@/lib/format"
import { messagePreview } from "@/lib/message-preview"
import { useLabels } from "@/lib/queries"
import type { Chat } from "@/lib/types"
import { cn } from "@/lib/utils"
import { HistoryDialog } from "@/pages/inbox/history-dialog"
import { LabelsDialog } from "@/pages/inbox/labels-dialog"
import { useChatName } from "@/lib/use-chat-name"

const chatPath = (deviceId: string, chat: string) =>
  devicePath(deviceId, `inbox/${encodeURIComponent(chat)}`)

export function ConversationList({
  deviceId,
  activeChat,
}: {
  deviceId: string
  activeChat?: string
}) {
  const [search, setSearch] = useState("")
  const chats = useChats(deviceId)
  const chatName = useChatName(deviceId)
  const { data: labels = [] } = useLabels()
  const [labelId, setLabelId] = useState<string>()
  // The label may have been deleted since.
  const filter = labels.find(({ id }) => id === labelId)
  const term = search.trim().toLowerCase()

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-col gap-3 p-4">
        <div className="flex items-center justify-between">
          <h1 className="font-heading text-lg font-semibold">{t("Inbox")}</h1>
          <div className="flex gap-2">
            <LabelsDialog />
            <HistoryDialog />
            <NewChatDialog deviceId={deviceId} />
          </div>
        </div>
        <SearchField
          label={t("Search conversations")}
          value={search}
          onChange={setSearch}
        />
        {labels.length > 0 && (
          <ToggleGroup
            aria-label={t("Show only chats with a label")}
            variant="outline"
            size="sm"
            spacing={1}
            className="max-h-20 flex-wrap overflow-y-auto"
            value={filter ? [filter.id] : []}
            onValueChange={([id]) => setLabelId(id)}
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
        )}
      </div>
      <ScrollArea className="min-h-0 flex-1 px-2 pb-2">
        <QueryState query={chats} rows={6}>
          {(all) => {
            const visible = all.filter(
              ({ chat, labels }) =>
                `${chatName(chat)} ${chat}`.toLowerCase().includes(term) &&
                (!filter || labels.some(({ id }) => id === filter.id))
            )
            if (visible.length === 0) {
              return (
                <EmptyState
                  icon={InboxIcon}
                  title={
                    term || filter ? t("No matches") : t("No messages yet")
                  }
                  description={
                    term
                      ? t("Try another name or number.")
                      : filter
                        ? t("No chat has the label “{name}”.", {
                            name: filter.name,
                          })
                        : t("Messages show up here as they come in and go out.")
                  }
                />
              )
            }
            return (
              <ItemGroup className="has-data-[size=sm]:gap-1">
                {visible.map((chat) => (
                  <ConversationItem
                    key={chat.chat}
                    deviceId={deviceId}
                    chat={chat}
                    name={chatName(chat.chat)}
                    active={chat.chat === activeChat}
                  />
                ))}
              </ItemGroup>
            )
          }}
        </QueryState>
      </ScrollArea>
    </div>
  )
}

function ConversationItem({
  deviceId,
  chat: { chat, unread, labels, last_message: message },
  name,
  active,
}: {
  deviceId: string
  chat: Chat
  name: string
  active: boolean
}) {
  const isGroup = isGroupJid(chat)
  return (
    <Item
      size="sm"
      className={cn(active && "bg-accent")}
      render={<Link to={chatPath(deviceId, chat)} />}
    >
      <ItemMedia>
        <ContactAvatar
          jid={chat}
          name={name}
          icon={isGroup ? UsersIcon : undefined}
        />
      </ItemMedia>
      <ItemContent className="min-w-0">
        <ItemTitle className="max-w-full">
          <span className="truncate">{name}</span>
        </ItemTitle>
        <ItemDescription className="truncate">
          {message.from_me
            ? t("You: ")
            : isGroup && message.sender_name
              ? `${message.sender_name}: `
              : ""}
          {messagePreview(message)}
        </ItemDescription>
        <ChatLabels labels={labels} />
      </ItemContent>
      <ItemActions className="flex-col items-end gap-1 self-start">
        <span className="text-xs text-muted-foreground tabular-nums">
          {formatWhen(message.time)}
        </span>
        {unread > 0 && (
          <Badge
            className="tabular-nums"
            aria-label={t("{count} unread", { count: unread })}
          >
            {unread}
          </Badge>
        )}
      </ItemActions>
    </Item>
  )
}

function NewChatDialog({ deviceId }: { deviceId: string }) {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [to, setTo] = useState("")

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button variant="outline" size="icon-sm" aria-label={t("New chat")} />
        }
      >
        <SquarePenIcon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("New chat")}</DialogTitle>
          <DialogDescription>
            {t("Write to a phone number or one of your groups.")}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            setOpen(false)
            setTo("")
            navigate(chatPath(deviceId, toJid(normalizeRecipient(to))))
          }}
        >
          <FieldGroup>
            <RecipientField value={to} onChange={setTo} />
            <Button type="submit" disabled={!!recipientError(to)}>
              {t("Open chat")}
            </Button>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
