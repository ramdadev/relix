import { PlusIcon, TagIcon } from "lucide-react"
import { useId, useState } from "react"

import { ChatLabel } from "@/components/chat-label"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { refreshChats } from "@/lib/chats"
import { refreshContacts } from "@/lib/contacts"
import { useAction, useDeviceApi, useLabels } from "@/lib/queries"
import type { Chat } from "@/lib/types"
import { LabelForm } from "@/components/label-form"

type NamedChat = Pick<Chat, "chat" | "custom_name" | "labels">

/** Names a chat and chooses its labels. */
export function ChatDialog({
  deviceId,
  chat,
  icon: Icon = TagIcon,
}: {
  deviceId: string
  chat: NamedChat
  icon?: React.ComponentType
}) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("Name and labels")}
            title={t("Name and labels")}
          />
        }
      >
        <Icon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Name and labels")}</DialogTitle>
          <DialogDescription>
            {t("Only you see these, in Relix. Nothing changes on WhatsApp.")}
          </DialogDescription>
        </DialogHeader>
        <ChatForm
          deviceId={deviceId}
          chat={chat}
          onDone={() => setOpen(false)}
        />
      </DialogContent>
    </Dialog>
  )
}

function ChatForm({
  deviceId,
  chat,
  onDone,
}: {
  deviceId: string
  chat: NamedChat
  onDone: () => void
}) {
  const id = useId()
  const device = useDeviceApi(deviceId)
  const { data: labels } = useLabels()
  const [name, setName] = useState(chat.custom_name)
  const [chosen, setChosen] = useState(chat.labels.map((label) => label.id))
  const [creating, setCreating] = useState(false)
  const save = useAction(
    () =>
      device.updateChat(chat.chat, {
        name,
        labels: chosen.filter(
          (id) => !labels || labels.some((label) => label.id === id)
        ),
      }),
    {
      success: t("Chat updated"),
      onSuccess: () => {
        refreshChats(deviceId)
        refreshContacts(deviceId)
        onDone()
      },
    }
  )

  return (
    <FieldGroup>
      <form
        id={`${id}-form`}
        onSubmit={(event) => {
          event.preventDefault()
          save.mutate()
        }}
      >
        <Field>
          <FieldLabel htmlFor={`${id}-name`}>{t("Name")}</FieldLabel>
          <Input
            id={`${id}-name`}
            value={name}
            maxLength={100}
            onChange={(event) => setName(event.target.value)}
          />
          <FieldDescription>
            {t("Leave empty to use the name from WhatsApp.")}
          </FieldDescription>
        </Field>
      </form>
      <Field>
        <FieldLabel id={`${id}-labels`}>{t("Labels")}</FieldLabel>
        {labels && labels.length > 0 && (
          <ToggleGroup
            aria-labelledby={`${id}-labels`}
            multiple
            variant="outline"
            size="sm"
            className="flex-wrap"
            value={chosen}
            onValueChange={setChosen}
          >
            {labels.map((label) => (
              <ToggleGroupItem
                key={label.id}
                value={label.id}
                aria-label={label.name}
                className="max-w-full px-1 opacity-60 aria-pressed:border-primary aria-pressed:bg-transparent aria-pressed:opacity-100 aria-pressed:ring-1 aria-pressed:ring-primary"
              >
                <ChatLabel label={label} />
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        )}
        {creating ? (
          <LabelForm
            onSaved={(label) => {
              setChosen((current) => [...current, label.id])
              setCreating(false)
            }}
            onCancel={() => setCreating(false)}
          />
        ) : (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="w-fit!"
            onClick={() => setCreating(true)}
          >
            <PlusIcon data-icon="inline-start" />
            {t("New label")}
          </Button>
        )}
      </Field>
      <SubmitButton
        form={`${id}-form`}
        pending={save.isPending}
        disabled={creating}
      >
        {t("Save")}
      </SubmitButton>
    </FieldGroup>
  )
}
