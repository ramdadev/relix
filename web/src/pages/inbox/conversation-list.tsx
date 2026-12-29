import { InboxIcon, SquarePenIcon, UsersIcon } from "lucide-react"
import { useState } from "react"
import { Link, useNavigate } from "react-router"

import { SearchField } from "@/components/search-field"
import { ScrollArea } from "@/components/ui/scroll-area"
import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState } from "@/components/query-state"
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
import { devicePath } from "@/lib/current-device"
import {
  formatTime,
  isGroupJid,
  normalizeRecipient,
  recipientError,
  toJid,
} from "@/lib/format"
import { lastReadAt, useLive, useMessages, type ChatMessage } from "@/lib/live"
import { messagePreview } from "@/lib/message-preview"
import { cn } from "@/lib/utils"
import { useChatName } from "@/pages/inbox/use-chat-name"

const chatPath = (deviceId: string, chat: string) =>
  devicePath(deviceId, `inbox/${encodeURIComponent(chat)}`)

function conversationsFrom(messages: ChatMessage[]) {
  const latest = new Map<string, ChatMessage>()
  for (const message of messages) {
    latest.delete(message.chat)
    latest.set(message.chat, message)
  }
  return [...latest.values()].reverse()
}

export function ConversationList({
  deviceId,
  activeChat,
}: {
  deviceId: string
  activeChat?: string
}) {
  const [search, setSearch] = useState("")
  const messages = useMessages(deviceId)
  const chatName = useChatName(deviceId)
  const live = useLive((state) => state)

  const conversations = conversationsFrom(messages)
  const term = search.trim().toLowerCase()
  const visible = conversations.filter(({ chat }) =>
    `${chatName(chat)} ${chat}`.toLowerCase().includes(term)
  )

  const unreadIn = (chat: string) =>
    messages.filter(
      (message) =>
        message.chat === chat &&
        !message.fromMe &&
        message.time > lastReadAt(live, deviceId, chat)
    ).length

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-col gap-3 p-4">
        <div className="flex items-center justify-between">
          <h1 className="font-heading text-lg font-semibold">Inbox</h1>
          <NewChatDialog deviceId={deviceId} />
        </div>
        <SearchField
          label="Search conversations"
          value={search}
          onChange={setSearch}
        />
      </div>
      <ScrollArea className="min-h-0 flex-1 px-2 pb-2">
        {visible.length === 0 ? (
          <EmptyState
            icon={InboxIcon}
            title={term ? "No matches" : "No messages yet"}
            description={
              term
                ? "Try another name or number."
                : "New messages show up here as they arrive."
            }
          />
        ) : (
          <ItemGroup className="has-data-[size=sm]:gap-1">
            {visible.map((message) => {
              const name = chatName(message.chat)
              const unread = unreadIn(message.chat)
              return (
                <Item
                  key={message.chat}
                  size="sm"
                  className={cn(message.chat === activeChat && "bg-accent")}
                  render={<Link to={chatPath(deviceId, message.chat)} />}
                >
                  <ItemMedia>
                    <ContactAvatar
                      jid={message.chat}
                      name={name}
                      icon={isGroupJid(message.chat) ? UsersIcon : undefined}
                    />
                  </ItemMedia>
                  <ItemContent className="min-w-0">
                    <ItemTitle className="max-w-full">
                      <span className="truncate">{name}</span>
                    </ItemTitle>
                    <ItemDescription className="truncate">
                      {message.fromMe
                        ? "You: "
                        : isGroupJid(message.chat) && message.senderName
                          ? `${message.senderName}: `
                          : ""}
                      {messagePreview(message)}
                    </ItemDescription>
                  </ItemContent>
                  <ItemActions className="flex-col items-end gap-1 self-start">
                    <span className="text-xs text-muted-foreground tabular-nums">
                      {formatTime(message.time)}
                    </span>
                    {unread > 0 && (
                      <Badge
                        className="tabular-nums"
                        aria-label={`${unread} unread`}
                      >
                        {unread}
                      </Badge>
                    )}
                  </ItemActions>
                </Item>
              )
            })}
          </ItemGroup>
        )}
      </ScrollArea>
    </div>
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
          <Button variant="outline" size="icon-sm" aria-label="New chat" />
        }
      >
        <SquarePenIcon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New chat</DialogTitle>
          <DialogDescription>
            Write to a phone number or one of your groups.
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
              Open chat
            </Button>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
