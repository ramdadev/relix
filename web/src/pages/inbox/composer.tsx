import {
  FileTextIcon,
  ImageIcon,
  MicIcon,
  PlusIcon,
  SendHorizontalIcon,
  VideoIcon,
  XIcon,
} from "lucide-react"
import { useEffect, useRef, useState } from "react"
import { flushSync } from "react-dom"

import { EmojiPicker } from "@/components/emoji-picker"
import { useFileDialog } from "@/components/file-field"
import {
  MESSAGE_TYPES,
  VOICE_MESSAGE,
  type MessageType,
  type SendFn,
} from "@/components/message-types"
import { SubmitButton } from "@/components/submit-button"
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentGroup,
  AttachmentMedia,
  AttachmentTitle,
} from "@/components/ui/attachment"
import { Badge } from "@/components/ui/badge"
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
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupText,
  InputGroupTextarea,
} from "@/components/ui/input-group"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { deviceApi } from "@/lib/api"
import { threadKey } from "@/lib/chats"
import {
  addDraftFiles,
  removeDraftFile,
  sendDraft,
  setDraftReply,
  setDraftText,
  useDraft,
  type DraftFile,
} from "@/lib/drafts"
import { formatBytes, isGroupJid } from "@/lib/format"
import { messagePreview } from "@/lib/message-preview"
import { useAction } from "@/lib/queries"
import { StickerPicker } from "@/pages/inbox/sticker-picker"

/** Files, and what is just text, are written in the box itself. */
const OTHER_TYPES = MESSAGE_TYPES.filter(
  ({ value }) =>
    !["text", "image", "video", "audio", "document"].includes(value)
)

type Props = { deviceId: string; chat: string }

/** Where you write to a chat, with everything WhatsApp can send. */
export function Composer({ deviceId, chat }: Props) {
  const { text, files, replyTo, sending } = useDraft(deviceId, chat)
  const [type, setType] = useState<MessageType>()
  const form = useRef<HTMLFormElement>(null)
  const textarea = useRef<HTMLTextAreaElement>(null)

  const add = useAction(
    ({ files, asDocument }: { files: File[]; asDocument?: boolean }) =>
      addDraftFiles(deviceId, chat, files, asDocument)
  )
  const send = useAction(() => sendDraft(deviceId, chat), {
    invalidate: [threadKey(deviceId, chat)],
  })
  const media = useFileDialog({
    accept: "image/*,video/*",
    multiple: true,
    label: t("Photos and videos"),
    onPick: (_, files) => add.mutate({ files }),
  })
  const documents = useFileDialog({
    multiple: true,
    label: t("Documents"),
    onPick: (_, files) => add.mutate({ files, asDocument: true }),
  })

  const replyId = replyTo?.id
  useEffect(() => {
    if (replyId) textarea.current?.focus()
  }, [replyId])

  const ready = text.trim() !== "" || files.some(({ sending }) => !sending)
  const submit = () => ready && send.mutate()

  function insert(emoji: string) {
    const box = textarea.current
    if (!box) return
    const { selectionStart, selectionEnd } = box
    flushSync(() =>
      setDraftText(
        deviceId,
        chat,
        text.slice(0, selectionStart) + emoji + text.slice(selectionEnd)
      )
    )
    const caret = selectionStart + emoji.length
    box.setSelectionRange(caret, caret)
  }

  return (
    <>
      {media.input}
      {documents.input}
      <form
        ref={form}
        className="border-t bg-card p-3"
        onSubmit={(event) => {
          event.preventDefault()
          submit()
        }}
      >
        <InputGroup className="h-auto">
          {(replyTo || files.length > 0) && (
            <InputGroupAddon
              align="block-start"
              className="flex-col items-stretch"
            >
              {replyTo && (
                <div className="flex items-center gap-2">
                  <InputGroupText className="min-w-0 flex-1">
                    <span className="truncate">
                      {t("Replying to: {text}", {
                        text: messagePreview(replyTo),
                      })}
                    </span>
                  </InputGroupText>
                  <InputGroupButton
                    size="icon-xs"
                    aria-label={t("Cancel reply")}
                    onClick={() => setDraftReply(deviceId, chat)}
                  >
                    <XIcon />
                  </InputGroupButton>
                </div>
              )}
              {files.length > 0 && (
                <AttachmentGroup aria-label={t("Files to send")} role="group">
                  {files.map((item, index) => (
                    <FileToSend
                      key={item.id}
                      item={item}
                      active={!!item.sending && index === 0}
                      onRemove={() => removeDraftFile(deviceId, chat, item.id)}
                    />
                  ))}
                </AttachmentGroup>
              )}
            </InputGroupAddon>
          )}
          <InputGroupTextarea
            ref={textarea}
            aria-label={t("Message")}
            placeholder={
              files.some(({ kind, sending }) => kind !== "audio" && !sending)
                ? t("Add a caption")
                : t("Write a message")
            }
            rows={1}
            className="max-h-40 min-h-10"
            value={text}
            onChange={(event) =>
              setDraftText(deviceId, chat, event.target.value)
            }
            onPaste={(event) => {
              const files = [...event.clipboardData.files]
              // Text copied from a document can come with a picture of itself.
              if (!files.length || event.clipboardData.getData("text/plain"))
                return
              event.preventDefault()
              add.mutate({ files })
            }}
            onKeyDown={(event) => {
              if (
                event.key === "Enter" &&
                !event.shiftKey &&
                !event.nativeEvent.isComposing
              ) {
                event.preventDefault()
                submit()
              }
            }}
          />
          <InputGroupAddon align="block-end" className="justify-between">
            <div className="flex items-center gap-1">
              <AttachMenu
                chat={chat}
                onMedia={media.open}
                onDocument={documents.open}
                onType={setType}
              />
              <EmojiPicker
                anchor={form}
                onPick={insert}
                onClose={() => textarea.current?.focus()}
              />
              <StickerPicker
                key={chat}
                anchor={form}
                deviceId={deviceId}
                chat={chat}
              />
              <InputGroupButton
                size="icon-sm"
                aria-label={t("Voice message")}
                title={t("Voice message")}
                onClick={() => setType(VOICE_MESSAGE)}
              >
                <MicIcon />
              </InputGroupButton>
            </div>
            <InputGroupButton
              type="submit"
              variant="default"
              size="icon-sm"
              aria-label={t("Send")}
              disabled={!ready}
            >
              {sending && !ready ? <Spinner /> : <SendHorizontalIcon />}
            </InputGroupButton>
          </InputGroupAddon>
        </InputGroup>
      </form>
      {/* Not inside the form, which would hear this one being submitted. */}
      <TypeDialog
        deviceId={deviceId}
        chat={chat}
        type={type}
        onClose={() => setType(undefined)}
      />
    </>
  )
}

const FILE_ICON = {
  image: ImageIcon,
  video: VideoIcon,
  audio: MicIcon,
  document: FileTextIcon,
}

function FileToSend({
  item: { file, kind, url, sending },
  active,
  onRemove,
}: {
  item: DraftFile
  active: boolean
  onRemove: () => void
}) {
  const Icon = FILE_ICON[kind]
  return (
    <Attachment
      size="sm"
      className="w-56"
      state={active ? "uploading" : "done"}
    >
      <AttachmentMedia variant={url ? "image" : "icon"}>
        {active ? <Spinner /> : url ? <img src={url} alt="" /> : <Icon />}
      </AttachmentMedia>
      <AttachmentContent>
        <AttachmentTitle title={file.name}>{file.name}</AttachmentTitle>
        <AttachmentDescription>{formatBytes(file.size)}</AttachmentDescription>
      </AttachmentContent>
      {!sending && (
        <AttachmentActions>
          <AttachmentAction
            type="button"
            aria-label={t("Remove {name}", { name: file.name })}
            onClick={onRemove}
          >
            <XIcon />
          </AttachmentAction>
        </AttachmentActions>
      )}
    </Attachment>
  )
}

function AttachMenu({
  chat,
  onMedia,
  onDocument,
  onType,
}: {
  chat: string
  onMedia: () => void
  onDocument: () => void
  onType: (type: MessageType) => void
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <InputGroupButton
            size="icon-sm"
            aria-label={t("Attach")}
            title={t("Attach")}
          />
        }
      >
        <PlusIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="start" className="min-w-52">
        <DropdownMenuGroup>
          <DropdownMenuItem onClick={onMedia}>
            <ImageIcon />
            {t("Photos and videos")}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={onDocument}>
            <FileTextIcon />
            {t("Documents")}
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          {OTHER_TYPES.filter(
            ({ groupOnly }) => !groupOnly || isGroupJid(chat)
          ).map((type) => (
            <DropdownMenuItem key={type.value} onClick={() => onType(type)}>
              <type.icon />
              {type.label}
              {type.experimental && (
                <Badge variant="warning" className="ml-auto">
                  {t("Experimental")}
                </Badge>
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** The form for a location, a poll and so on. */
function TypeDialog({
  deviceId,
  chat,
  type,
  onClose,
}: Props & { type?: MessageType; onClose: () => void }) {
  const { replyTo } = useDraft(deviceId, chat)
  const send = useAction(
    (run: SendFn) => run(deviceApi(deviceId, replyTo), chat),
    {
      invalidate: [threadKey(deviceId, chat)],
      onSuccess: () => {
        setDraftReply(deviceId, chat)
        onClose()
      },
    }
  )
  return (
    <Dialog open={!!type} onOpenChange={(open) => !open && onClose()}>
      {type && (
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{type.label}</DialogTitle>
            <DialogDescription>{type.description}</DialogDescription>
          </DialogHeader>
          <type.Form
            submit={(run) => send.mutate(run)}
            footer={({ disabled } = {}) => (
              <SubmitButton
                icon={SendHorizontalIcon}
                pending={send.isPending}
                disabled={disabled}
              >
                {t("Send")}
              </SubmitButton>
            )}
          />
        </DialogContent>
      )}
    </Dialog>
  )
}
