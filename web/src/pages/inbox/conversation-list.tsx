import {
  ArchiveIcon,
  ArrowLeftIcon,
  InboxIcon,
  PinIcon,
  SquarePenIcon,
  UsersIcon,
} from "lucide-react"
import { useState } from "react"
import { Link, useNavigate } from "react-router"

import { ChatLabel } from "@/components/chat-label"
import { SearchField } from "@/components/search-field"
import { ScrollArea } from "@/components/ui/scroll-area"
import { LabelFilter } from "@/components/label-filter"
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
import { useDraft } from "@/lib/drafts"
import { messagePreview } from "@/lib/message-preview"
import { useLabels } from "@/lib/queries"
import type { Chat, Label } from "@/lib/types"
import { cn } from "@/lib/utils"
import { ChatMenu } from "@/pages/inbox/chat-menu"
import { HistoryDialog } from "@/pages/inbox/history-dialog"
import { MessageStatus } from "@/pages/inbox/message-status"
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
  const [inArchive, setInArchive] = useState(false)

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-col gap-3 p-4">
        <div className="flex items-center justify-between">
          {inArchive ? (
            <div className="flex items-center gap-1">
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("Back to the inbox")}
                onClick={() => setInArchive(false)}
              >
                <ArrowLeftIcon />
              </Button>
              <h1 className="font-heading text-lg font-semibold">
                {t("Archived")}
              </h1>
            </div>
          ) : (
            <h1 className="font-heading text-lg font-semibold">{t("Inbox")}</h1>
          )}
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
        <LabelFilter
          title={t("Show only chats with a label")}
          labels={labels}
          value={filter?.id}
          onChange={setLabelId}
        />
      </div>
      <ScrollArea className="min-h-0 flex-1 px-2 pb-2">
        <QueryState query={chats} rows={6}>
          {(all) => {
            // Searching goes through the archive too, like on the phone.
            const visible = all
              .filter(
                ({ chat, labels, archived }) =>
                  (term || archived === inArchive) &&
                  `${chatName(chat)} ${chat}`.toLowerCase().includes(term) &&
                  (!filter || labels.some(({ id }) => id === filter.id))
              )
              .toSorted((a, b) => Number(b.pinned) - Number(a.pinned))
            const archived = all.filter((chat) => chat.archived)
            const archiveLink = !inArchive && !term && archived.length > 0 && (
              <ArchiveLink chats={archived} onOpen={() => setInArchive(true)} />
            )
            if (visible.length === 0 && !(archiveLink && !filter)) {
              return (
                <EmptyState
                  icon={inArchive ? ArchiveIcon : InboxIcon}
                  title={
                    term || filter
                      ? t("No matches")
                      : inArchive
                        ? t("No archived chats")
                        : t("No messages yet")
                  }
                  description={
                    term
                      ? t("Try another name or number.")
                      : filter
                        ? t("No chat has the label “{name}”.", {
                            name: filter.name,
                          })
                        : inArchive
                          ? t(
                              "Chats you archive here or on the phone show up here."
                            )
                          : t(
                              "Messages show up here as they come in and go out."
                            )
                  }
                />
              )
            }
            return (
              <ItemGroup className="has-data-[size=sm]:gap-1">
                {archiveLink}
                {visible.map((chat) => (
                  <ConversationItem
                    key={chat.chat}
                    deviceId={deviceId}
                    chat={chat}
                    showArchived={!inArchive}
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
  chat: item,
  name,
  active,
  showArchived,
}: {
  deviceId: string
  chat: Chat
  name: string
  active: boolean
  showArchived: boolean
}) {
  const { chat, unread, labels, pinned, archived, last_message: message } = item
  const isGroup = isGroupJid(chat)
  const draft = useDraft(deviceId, chat)
  // The open chat has it in the box where you write.
  const showDraft = !active && (draft.text.trim() || draft.files.length > 0)
  return (
    <div className="group/chat relative">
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
            <span className="min-w-0 truncate">{name}</span>
            <RowLabels labels={labels} />
          </ItemTitle>
          <ItemDescription className="truncate">
            {showDraft ? (
              <>
                <span className="font-medium text-primary">{t("Draft:")}</span>{" "}
                {draft.text.trim() ||
                  t("{count} files", { count: draft.files.length })}
              </>
            ) : (
              <>
                {!message.revoked && <MessageStatus status={message.status} />}
                {message.status && " "}
                {message.from_me
                  ? t("You: ")
                  : isGroup && message.sender_name
                    ? `${message.sender_name}: `
                    : ""}
                {messagePreview(message)}
              </>
            )}
          </ItemDescription>
        </ItemContent>
        <ItemActions className="flex-col items-end gap-1 self-start">
          <span className="text-xs text-muted-foreground tabular-nums">
            {formatWhen(message.time)}
          </span>
          <span className="flex h-5 items-center gap-1.5 transition-[padding] md:group-focus-within/chat:pr-6 md:group-hover/chat:pr-6 md:group-has-aria-expanded/chat:pr-6">
            {archived && showArchived && (
              <Badge variant="outline">{t("Archived")}</Badge>
            )}
            {pinned && (
              <PinIcon
                role="img"
                aria-label={t("Pinned")}
                className="size-3.5 text-muted-foreground"
              />
            )}
            {unread > 0 && (
              <Badge
                className="tabular-nums"
                aria-label={t("{count} unread", { count: unread })}
              >
                {unread}
              </Badge>
            )}
          </span>
        </ItemActions>
      </Item>
      {/* Next to the link, not in it. On phones the open chat has this menu. */}
      <div className="absolute top-7.75 right-2 hidden opacity-0 transition-opacity group-focus-within/chat:opacity-100 group-hover/chat:opacity-100 has-aria-expanded:opacity-100 md:block">
        <ChatMenu deviceId={deviceId} chat={item} size="icon-xs" />
      </div>
    </div>
  )
}

/** The first label and how many more there are, so every row has the same height. */
function RowLabels({ labels: [first, ...more] }: { labels: Label[] }) {
  if (!first) return null
  const names = more.map((label) => label.name).join(", ")
  return (
    <span className="flex shrink-0 items-center gap-1">
      <ChatLabel label={first} className="h-4.5 max-w-20 px-1.5" />
      {more.length > 0 && (
        <Badge
          variant="secondary"
          className="h-4.5 px-1.5"
          title={names}
          aria-label={names}
        >
          +{more.length}
        </Badge>
      )}
    </span>
  )
}

/** Opens the archive, with the number of unread messages in it. */
function ArchiveLink({ chats, onOpen }: { chats: Chat[]; onOpen: () => void }) {
  const unread = chats.reduce((total, chat) => total + chat.unread, 0)
  return (
    <Button
      variant="ghost"
      className="h-10 w-full justify-start gap-3 px-3"
      onClick={onOpen}
    >
      <ArchiveIcon className="text-muted-foreground" />
      {t("Archived")}
      <span className="ml-auto text-xs font-normal text-muted-foreground tabular-nums">
        {unread > 0 ? t("{count} unread", { count: unread }) : chats.length}
      </span>
    </Button>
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
