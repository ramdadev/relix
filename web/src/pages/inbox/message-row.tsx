import {
  CheckCheckIcon,
  ChevronDownIcon,
  CopyIcon,
  EllipsisIcon,
  ForwardIcon,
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
import {
  Message,
  MessageContent,
  MessageFooter,
  MessageHeader,
} from "@/components/ui/message"
import { Textarea } from "@/components/ui/textarea"
import { copyText } from "@/lib/clipboard"
import {
  canSendTo,
  formatDateTime,
  formatPhone,
  formatTime,
  isGroupJid,
  normalizeRecipient,
  recipientError,
} from "@/lib/format"
import { patchMessage, type ChatMessage } from "@/lib/live"
import { useAction, useDeviceApi } from "@/lib/queries"
import { cn } from "@/lib/utils"
import { MediaAttachment } from "@/pages/inbox/media-attachment"

/** Emoji and the name screen readers announce. */
const REACTIONS: Record<string, string> = {
  "👍": "thumbs up",
  "❤️": "heart",
  "😂": "laughing",
  "😮": "surprised",
  "😢": "crying",
  "🙏": "folded hands",
}

const PIN_DURATIONS = [
  { label: "24 hours", seconds: 86_400 },
  { label: "7 days", seconds: 604_800 },
  { label: "30 days", seconds: 2_592_000 },
]

/** Longer texts start folded, so one message can't fill the screen. */
const PREVIEW_LENGTH = 600

/** Consecutive messages from one sender, with the name and time shown once. */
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
  const align = first.fromMe ? "end" : "start"

  return (
    <Message align={align}>
      <MessageContent>
        {!first.fromMe && isGroupJid(first.chat) && (
          <MessageHeader>
            {first.senderName || formatPhone(first.sender)}
          </MessageHeader>
        )}
        <BubbleGroup className="w-full">
          {messages.map((message) => (
            <MessageBubble
              key={message.id}
              deviceId={deviceId}
              message={message}
              onReply={() => onReply(message)}
            />
          ))}
        </BubbleGroup>
        <MessageFooter className="tabular-nums">
          {formatTime(messages[messages.length - 1].time)}
        </MessageFooter>
      </MessageContent>
    </Message>
  )
}

type BubbleProps = {
  deviceId: string
  message: ChatMessage
  onReply: () => void
}

function MessageBubble({ deviceId, message, onReply }: BubbleProps) {
  const { fromMe, reaction } = message
  const align = fromMe ? "end" : "start"

  if (message.revoked) {
    return (
      <Bubble align={align} variant="outline">
        <BubbleContent className="text-muted-foreground italic">
          You deleted this message
        </BubbleContent>
      </Bubble>
    )
  }

  const notes = [
    message.starred && "Starred",
    message.pinned && "Pinned",
    message.edited && "Edited",
  ].filter(Boolean)

  return (
    <Bubble
      align={align}
      variant={fromMe ? "default" : "muted"}
      // Reactions hang below the bubble.
      className={cn(reaction && "mb-4")}
    >
      <BubbleContent className="flex flex-col gap-2">
        {message.quoted && (
          <span className="line-clamp-2 border-l-2 border-current pl-2 text-xs">
            {message.quoted}
          </span>
        )}
        {message.mediaType && (
          <MediaAttachment deviceId={deviceId} message={message} />
        )}
        {message.text && <MessageText text={message.text} />}
        {notes.length > 0 && (
          <span className="text-xs">{notes.join(" · ")}</span>
        )}
      </BubbleContent>
      {reaction && (
        <BubbleReactions
          align={fromMe ? "start" : "end"}
          role="img"
          aria-label={`Reaction: ${REACTIONS[reaction] ?? reaction}`}
        >
          <span>{reaction}</span>
        </BubbleReactions>
      )}
      {message.hasId && canSendTo(message.chat) && (
        <div
          className={cn(
            "absolute top-2 px-1 transition-opacity group-hover/bubble:opacity-100 focus-within:opacity-100 has-aria-expanded:opacity-100 pointer-fine:opacity-0",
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

function MessageText({ text }: { text: string }) {
  const [open, setOpen] = useState(false)
  // Split by character, so an emoji is never cut in half.
  const characters = Array.from(text)
  if (characters.length <= PREVIEW_LENGTH) {
    return <span className="whitespace-pre-wrap">{text}</span>
  }

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <span className="whitespace-pre-wrap">
        {open ? text : `${characters.slice(0, PREVIEW_LENGTH).join("")}…`}
      </span>
      <CollapsibleTrigger
        render={
          <Button
            variant="link"
            className="flex h-auto gap-1 p-0 pt-1 text-current underline"
          />
        }
      >
        {open ? "Show less" : "Show more"}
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
  const [dialog, setDialog] = useState<"edit" | "forward" | "delete">()
  const closeDialog = (open: boolean) => !open && setDialog(undefined)
  const patch = (changes: Partial<ChatMessage>) =>
    patchMessage(deviceId, id, changes)

  const react = useAction(
    (emoji: string) => device.react(chat, id, sender, emoji),
    { onSuccess: (_, emoji) => patch({ reaction: emoji || undefined }) }
  )
  const star = useAction((starred: boolean) => device.star(chat, id, starred), {
    onSuccess: (_, starred) => patch({ starred }),
  })
  const pin = useAction(
    ({ pinned, seconds }: { pinned: boolean; seconds?: number }) =>
      device.pin(chat, id, pinned, seconds),
    { onSuccess: (_, { pinned }) => patch({ pinned }) }
  )
  const markRead = useAction(() => device.markRead(chat, id, sender), {
    success: "Read receipt sent",
  })
  const revoke = useAction(() => device.revoke(chat, id), {
    onSuccess: () => patch({ revoked: true }),
  })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label="Message actions"
            />
          }
        >
          <EllipsisIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align={message.fromMe ? "end" : "start"}
          className="min-w-48"
        >
          <DropdownMenuGroup>
            <DropdownMenuLabel>
              {formatDateTime(message.time)}
            </DropdownMenuLabel>
            <DropdownMenuItem onClick={onReply}>
              <ReplyIcon />
              Reply
            </DropdownMenuItem>
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                <SmileIcon />
                React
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
                {message.reaction && (
                  <DropdownMenuGroup>
                    <DropdownMenuItem onClick={() => react.mutate("")}>
                      Remove reaction
                    </DropdownMenuItem>
                  </DropdownMenuGroup>
                )}
              </DropdownMenuSubContent>
            </DropdownMenuSub>
            {/* The server can only forward messages it received. */}
            {!message.fromMe && (
              <>
                <DropdownMenuItem onClick={() => setDialog("forward")}>
                  <ForwardIcon />
                  Forward
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => markRead.mutate()}>
                  <CheckCheckIcon />
                  Mark as read
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => star.mutate(!message.starred)}>
              {message.starred ? <StarOffIcon /> : <StarIcon />}
              {message.starred ? "Unstar" : "Star"}
            </DropdownMenuItem>
            {message.pinned ? (
              <DropdownMenuItem onClick={() => pin.mutate({ pinned: false })}>
                <PinOffIcon />
                Unpin
              </DropdownMenuItem>
            ) : (
              <DropdownMenuSub>
                <DropdownMenuSubTrigger>
                  <PinIcon />
                  Pin for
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
              Copy message ID
            </DropdownMenuItem>
          </DropdownMenuGroup>
          {message.fromMe && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuGroup>
                {!message.mediaType && (
                  <DropdownMenuItem onClick={() => setDialog("edit")}>
                    <PencilIcon />
                    Edit
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setDialog("delete")}
                >
                  <Trash2Icon />
                  Delete for everyone
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={closeDialog}
        title="Delete this message for everyone?"
        description="People in the chat will see that a message was deleted."
        action="Delete"
        onConfirm={() => revoke.mutateAsync()}
      />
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
    onSuccess: () => {
      patchMessage(deviceId, message.id, { text, edited: true })
      onDone()
    },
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
        <DialogTitle>Edit message</DialogTitle>
        <DialogDescription>
          WhatsApp allows edits for about 15 minutes after sending.
        </DialogDescription>
      </DialogHeader>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="edit-text">Message</FieldLabel>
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
          Save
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
    { success: "Message forwarded", onSuccess: onDone }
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
        <DialogTitle>Forward message</DialogTitle>
        <DialogDescription>
          Works for the last 200 messages the server received since it started.
        </DialogDescription>
      </DialogHeader>
      <FieldGroup>
        <RecipientField value={to} onChange={setTo} />
        <SubmitButton
          pending={forward.isPending}
          disabled={!!recipientError(to)}
        >
          Forward
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
