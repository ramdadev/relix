import {
  CheckCheckIcon,
  ChevronDownIcon,
  CopyIcon,
  EllipsisIcon,
  ForwardIcon,
  InfoIcon,
  PencilIcon,
  PinIcon,
  PinOffIcon,
  ReplyIcon,
  SmileIcon,
  StarIcon,
  StarOffIcon,
  Trash2Icon,
} from "lucide-react"
import { useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { RecipientField } from "@/components/recipient-field"
import { SubmitButton } from "@/components/submit-button"
import {
  Bubble,
  BubbleContent,
  BubbleGroup,
  BubbleReactions,
} from "@/components/ui/bubble"
import { Button } from "@/components/ui/button"
import { Collapsible, CollapsibleTrigger } from "@/components/ui/collapsible"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Message, MessageContent } from "@/components/ui/message"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { copyText } from "@/lib/clipboard"
import {
  canSendTo,
  formatDateTime,
  formatPhone,
  formatTime,
  isGroupJid,
  normalizeRecipient,
  recipientError,
  toJid,
} from "@/lib/format"
import { nameMentions } from "@/lib/mentions"
import { TYPE_LABEL } from "@/lib/message-preview"
import { useAction, useDeviceApi } from "@/lib/queries"
import type { ChatMessage } from "@/lib/types"
import { cn } from "@/lib/utils"
import { LinkedText, LinkPreview } from "@/pages/inbox/links"
import { MessageInfoPanel } from "@/pages/inbox/message-info"
import { MessageStatus } from "@/pages/inbox/message-status"
import { isMedia, MediaAttachment } from "@/pages/inbox/media-attachment"

/** Emoji and the name screen readers announce. */
const REACTIONS: Record<string, string> = {
  "👍": t("thumbs up"),
  "❤️": "heart",
  "😂": "laughing",
  "😮": "surprised",
  "😢": "crying",
  "🙏": t("folded hands"),
}

const PIN_DURATIONS = [
  { label: t("24 hours"), seconds: 86_400 },
  { label: t("7 days"), seconds: 604_800 },
  { label: t("30 days"), seconds: 2_592_000 },
]

/** Longer texts start folded, so one message can't fill the screen. */
const PREVIEW_LENGTH = 600

/** Consecutive messages from one sender, with the name and tail on the first. */
export function MessageRow({
  deviceId,
  messages,
  onReply,
}: {
  deviceId: string
  messages: ChatMessage[]
  onReply: (message: ChatMessage) => void
}) {
  const [first] = messages
  const align = first.from_me ? "end" : "start"

  return (
    <Message align={align}>
      <MessageContent>
        <BubbleGroup className="w-full gap-1">
          {messages.map((message) => (
            <MessageBubble
              key={message.id}
              deviceId={deviceId}
              message={message}
              first={message === first}
              onReply={() => onReply(message)}
            />
          ))}
        </BubbleGroup>
      </MessageContent>
    </Message>
  )
}

type BubbleProps = {
  deviceId: string
  message: ChatMessage
  onReply: () => void
}

function MessageBubble({
  deviceId,
  message,
  first,
  onReply,
}: BubbleProps & { first: boolean }) {
  const { from_me: fromMe, type, reactions = [] } = message
  const emoji = [...new Set(reactions.map((reaction) => reaction.emoji))]
  const align = fromMe ? "end" : "start"

  const variant = fromMe ? "default" : "muted"
  const sender = first && !fromMe && isGroupJid(message.chat) && (
    <span className="text-xs font-medium text-primary">
      {message.sender_name || formatPhone(message.sender)}
    </span>
  )

  if (message.revoked) {
    return (
      <Bubble align={align} variant={variant} tail={first}>
        <BubbleContent className="flex flex-col gap-1 px-2.5 py-1.5">
          {sender}
          <WithDetails message={message}>
            <span className="italic">{t("This message was deleted")}</span>
          </WithDetails>
        </BubbleContent>
      </Bubble>
    )
  }

  return (
    <Bubble
      align={align}
      variant={variant}
      tail={first}
      // Reactions hang below the bubble.
      className={cn(emoji.length > 0 && "mb-6")}
    >
      <BubbleContent className="flex flex-col gap-1 px-2.5 py-1.5">
        {sender}
        {message.quoted && (
          <span className="line-clamp-2 border-l-2 border-current pl-2 text-xs">
            {nameMentions(message.quoted, message.mentions)}
          </span>
        )}
        {message.link && (
          <LinkPreview
            deviceId={deviceId}
            id={message.id}
            link={message.link}
          />
        )}
        {isMedia(type) ? (
          <MediaAttachment deviceId={deviceId} message={message} kind={type} />
        ) : (
          type !== "text" && (
            <span className="text-xs font-medium">{TYPE_LABEL[type]}</span>
          )
        )}
        <WithDetails message={message}>
          {message.text && (
            <MessageText text={message.text} mentions={message.mentions} />
          )}
        </WithDetails>
      </BubbleContent>
      {emoji.length > 0 && (
        <BubbleReactions
          align={fromMe ? "start" : "end"}
          role="img"
          aria-label={t("Reactions: {names}", {
            names: emoji.map((item) => REACTIONS[item] ?? item).join(", "),
          })}
        >
          <span>
            {emoji.join(" ")}
            {reactions.length > 1 && ` ${reactions.length}`}
          </span>
        </BubbleReactions>
      )}
      {canSendTo(message.chat) && (
        <div
          className={cn(
            "absolute top-1 px-1 transition-opacity group-hover/bubble:opacity-100 focus-within:opacity-100 has-aria-expanded:opacity-100 pointer-fine:opacity-0",
            fromMe ? "right-full" : "left-full"
          )}
        >
          <MessageMenu
            deviceId={deviceId}
            message={message}
            onReply={onReply}
          />
        </div>
      )}
    </Bubble>
  )
}

/** The time goes behind a short text and below a long one. */
function WithDetails({
  message,
  children,
}: {
  message: ChatMessage
  children?: React.ReactNode
}) {
  const details = [
    message.starred && t("Starred"),
    message.pinned && t("Pinned"),
    message.edited && t("Edited"),
    formatTime(message.time),
  ].filter(Boolean)

  return (
    <div className="flex flex-wrap items-end justify-end gap-x-3">
      {children && <div className="mr-auto min-w-0">{children}</div>}
      <span
        className={cn(
          "flex items-center gap-1 text-xs tabular-nums",
          !message.from_me && "text-muted-foreground"
        )}
      >
        {details.join(" · ")}
        {!message.revoked && <MessageStatus status={message.status} onBubble />}
      </span>
    </div>
  )
}

function MessageText({
  text,
  mentions,
}: {
  text: string
  mentions: ChatMessage["mentions"]
}) {
  const [open, setOpen] = useState(false)
  // Split by character, so an emoji is never cut in half.
  const characters = Array.from(text)
  if (characters.length <= PREVIEW_LENGTH) {
    return (
      <span className="wrap-anywhere whitespace-pre-wrap">
        <LinkedText text={text} mentions={mentions} />
      </span>
    )
  }
  const cut = characters.slice(0, PREVIEW_LENGTH).join("").length

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <span className="wrap-anywhere whitespace-pre-wrap">
        <LinkedText
          text={text}
          mentions={mentions}
          end={open ? undefined : cut}
        />
        {!open && "…"}
      </span>
      <CollapsibleTrigger
        render={
          <Button
            variant="link"
            className="flex h-auto gap-1 p-0 pt-1 text-current underline"
          />
        }
      >
        {open ? t("Show less") : t("Show more")}
        <ChevronDownIcon
          data-icon="inline-end"
          className="group-data-panel-open/button:rotate-180"
        />
      </CollapsibleTrigger>
    </Collapsible>
  )
}

function MessageMenu({ deviceId, message, onReply }: BubbleProps) {
  const device = useDeviceApi(deviceId)
  const { id, chat, sender } = message
  const [dialog, setDialog] = useState<"info" | "edit" | "forward" | "delete">()
  const closeDialog = (open: boolean) => !open && setDialog(undefined)
  const reacted = message.reactions?.some(
    (reaction) => reaction.sender === toJid(deviceId)
  )

  // The server announces each change, which updates the message here.
  const react = useAction((emoji: string) =>
    device.react(chat, id, sender, emoji)
  )
  const star = useAction((starred: boolean) => device.star(chat, id, starred))
  const pin = useAction(
    ({ pinned, seconds }: { pinned: boolean; seconds?: number }) =>
      device.pin(chat, id, pinned, seconds)
  )
  const markRead = useAction(() => device.markRead(chat, id, sender), {
    success: t("Read receipt sent"),
  })
  const revoke = useAction(() => device.revoke(chat, id))

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={t("Message actions")}
            />
          }
        >
          <EllipsisIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align={message.from_me ? "end" : "start"}
          className="min-w-48"
        >
          <DropdownMenuGroup>
            <DropdownMenuLabel>
              {formatDateTime(message.time)}
            </DropdownMenuLabel>
            <DropdownMenuItem onClick={onReply}>
              <ReplyIcon />
              {t("Reply")}
            </DropdownMenuItem>
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                <SmileIcon />
                {t("React")}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                <DropdownMenuGroup className="flex">
                  {Object.entries(REACTIONS).map(([emoji, name]) => (
                    <DropdownMenuItem
                      key={emoji}
                      aria-label={name}
                      onClick={() => react.mutate(emoji)}
                    >
                      {emoji}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuGroup>
                {reacted && (
                  <DropdownMenuGroup>
                    <DropdownMenuItem onClick={() => react.mutate("")}>
                      {t("Remove reaction")}
                    </DropdownMenuItem>
                  </DropdownMenuGroup>
                )}
              </DropdownMenuSubContent>
            </DropdownMenuSub>
            <DropdownMenuItem onClick={() => setDialog("forward")}>
              <ForwardIcon />
              {t("Forward")}
            </DropdownMenuItem>
            {message.from_me && (
              <DropdownMenuItem onClick={() => setDialog("info")}>
                <InfoIcon />
                {t("Message info")}
              </DropdownMenuItem>
            )}
            {!message.from_me && (
              <DropdownMenuItem onClick={() => markRead.mutate()}>
                <CheckCheckIcon />
                {t("Mark as read")}
              </DropdownMenuItem>
            )}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => star.mutate(!message.starred)}>
              {message.starred ? <StarOffIcon /> : <StarIcon />}
              {message.starred ? t("Unstar") : t("Star")}
            </DropdownMenuItem>
            {message.pinned ? (
              <DropdownMenuItem onClick={() => pin.mutate({ pinned: false })}>
                <PinOffIcon />
                {t("Unpin")}
              </DropdownMenuItem>
            ) : (
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <PinIcon />
                  {t("Pin for")}
                </DropdownMenuSubTrigger>
                <DropdownMenuSubContent>
                  <DropdownMenuGroup>
                    {PIN_DURATIONS.map(({ label, seconds }) => (
                      <DropdownMenuItem
                        key={seconds}
                        onClick={() => pin.mutate({ pinned: true, seconds })}
                      >
                        {label}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuGroup>
                </DropdownMenuSubContent>
              </DropdownMenuSub>
            )}
            <DropdownMenuItem onClick={() => copyText(id)}>
              <CopyIcon />
              {t("Copy message ID")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
          {message.from_me && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuGroup>
                {message.type === "text" && (
                  <DropdownMenuItem onClick={() => setDialog("edit")}>
                    <PencilIcon />
                    {t("Edit")}
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDialog("delete")}
                >
                  <Trash2Icon />
                  {t("Delete for everyone")}
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={closeDialog}
        title={t("Delete this message for everyone?")}
        description={t(
          "People in the chat will see that a message was deleted."
        )}
        action={t("Delete")}
        onConfirm={() => revoke.mutateAsync()}
      />
      <Dialog open={dialog === "info"} onOpenChange={closeDialog}>
        <DialogContent>
          <MessageInfoPanel deviceId={deviceId} message={message} />
        </DialogContent>
      </Dialog>
      <Dialog open={dialog === "edit"} onOpenChange={closeDialog}>
        <DialogContent>
          <EditForm
            deviceId={deviceId}
            message={message}
            onDone={() => setDialog(undefined)}
          />
        </DialogContent>
      </Dialog>
      <Dialog open={dialog === "forward"} onOpenChange={closeDialog}>
        <DialogContent>
          <ForwardForm
            deviceId={deviceId}
            message={message}
            onDone={() => setDialog(undefined)}
          />
        </DialogContent>
      </Dialog>
    </>
  )
}

type DialogFormProps = {
  deviceId: string
  message: ChatMessage
  onDone: () => void
}

function EditForm({ deviceId, message, onDone }: DialogFormProps) {
  const device = useDeviceApi(deviceId)
  const [text, setText] = useState(message.text ?? "")
  const edit = useAction(() => device.edit(message.chat, message.id, text), {
    onSuccess: onDone,
  })

  return (
    <form
      className="contents"
      onSubmit={(event) => {
        event.preventDefault()
        edit.mutate()
      }}
    >
      <DialogHeader>
        <DialogTitle>{t("Edit message")}</DialogTitle>
        <DialogDescription>
          {t("WhatsApp allows edits for about 15 minutes after sending.")}
        </DialogDescription>
      </DialogHeader>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="edit-text">{t("Message")}</FieldLabel>
          <Textarea
            id="edit-text"
            value={text}
            onChange={(event) => setText(event.target.value)}
            required
          />
        </Field>
        <SubmitButton
          pending={edit.isPending}
          disabled={!text.trim() || text === message.text}
        >
          {t("Save")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}

function ForwardForm({ deviceId, message, onDone }: DialogFormProps) {
  const device = useDeviceApi(deviceId)
  const [to, setTo] = useState("")
  const forward = useAction(
    () => device.forward(message.id, normalizeRecipient(to)),
    { success: t("Message forwarded"), onSuccess: onDone }
  )

  return (
    <form
      className="contents"
      onSubmit={(event) => {
        event.preventDefault()
        forward.mutate()
      }}
    >
      <DialogHeader>
        <DialogTitle>{t("Forward message")}</DialogTitle>
        <DialogDescription>
          {t("Sends a copy to another person or group.")}
        </DialogDescription>
      </DialogHeader>
      <FieldGroup>
        <RecipientField value={to} onChange={setTo} />
        <SubmitButton
          pending={forward.isPending}
          disabled={!!recipientError(to)}
        >
          {t("Forward")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
