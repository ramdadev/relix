import { useQuery } from "@tanstack/react-query"
import { BotIcon } from "lucide-react"
import { useId, useState } from "react"
import { Link } from "react-router"

import { QueryState } from "@/components/query-state"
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
import { Textarea } from "@/components/ui/textarea"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t, tx } from "@/i18n"
import { isGroupJid } from "@/lib/format"
import {
  keys,
  useAction,
  useAi,
  useAiSkills,
  useDeviceApi,
} from "@/lib/queries"
import type { AiState, ChatAi } from "@/lib/types"

const REPLY = [
  { value: "default", label: t("Default") },
  { value: "always", label: t("Always") },
  { value: "never", label: t("Never") },
] as const

/** Decides whether the AI answers in a chat, and what it should know there. */
export function ChatAiDialog({
  deviceId,
  chat,
}: {
  deviceId: string
  chat: string
}) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("AI in this chat")}
            title={t("AI in this chat")}
          />
        }
      >
        <BotIcon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("AI in this chat")}</DialogTitle>
          <DialogDescription>
            {t(
              "Added to the general instructions and the skills for all chats."
            )}
          </DialogDescription>
        </DialogHeader>
        <ChatAiLoader
          deviceId={deviceId}
          chat={chat}
          onDone={() => setOpen(false)}
        />
      </DialogContent>
    </Dialog>
  )
}

type Props = { deviceId: string; chat: string; onDone: () => void }

function ChatAiLoader(props: Props) {
  const device = useDeviceApi(props.deviceId)
  const saved = useQuery({
    queryKey: keys.device(props.deviceId, "chat-ai", props.chat),
    queryFn: () => device.chatAi(props.chat),
    gcTime: 0, // the form starts from what is saved now
  })
  return (
    <QueryState query={saved}>
      {(value) => <ChatAiForm {...props} saved={value} />}
    </QueryState>
  )
}

function replyNote(reply: ChatAi["reply"], group: boolean, ai?: AiState) {
  if (reply === "never") return t("The AI stays silent here.")
  if (reply === "always")
    return group
      ? t("Answers every text message in this group, visible to everyone.")
      : t("Answers here.")
  if (group && ai)
    return ai.skip_groups
      ? t("Follows the settings: no answers in groups.")
      : t("Follows the settings: also answers in groups.")
  return t("Follows the settings.")
}

function ChatAiForm({
  deviceId,
  chat,
  saved,
  onDone,
}: Props & { saved: ChatAi }) {
  const id = useId()
  const device = useDeviceApi(deviceId)
  const { data: ai } = useAi()
  const { data: skills } = useAiSkills()
  const [reply, setReply] = useState(saved.reply)
  const [instructions, setInstructions] = useState(saved.instructions)
  const [chosen, setChosen] = useState(saved.skills)
  const choices = skills?.filter((skill) => !skill.all_chats) ?? []
  const off =
    ai && (!ai.enabled || ai.disabled_devices.includes(deviceId))
      ? ai.enabled
        ? t("Auto-reply is off for this number.")
        : t("Auto-reply is off.")
      : undefined

  const save = useAction(
    () =>
      device.setChatAi(chat, {
        reply,
        instructions,
        // Leaves out skills that were deleted in the meantime.
        skills: chosen.filter(
          (id) => !skills || skills.some((skill) => skill.id === id)
        ),
      }),
    { success: t("AI updated for this chat"), onSuccess: onDone }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel id={`${id}-reply`}>{t("Answer here")}</FieldLabel>
          <ToggleGroup
            aria-labelledby={`${id}-reply`}
            variant="outline"
            value={[reply]}
            onValueChange={([value]) =>
              value && setReply(value as ChatAi["reply"])
            }
          >
            {REPLY.map(({ value, label }) => (
              <ToggleGroupItem
                key={value}
                value={value}
                className="aria-pressed:bg-primary aria-pressed:text-primary-foreground"
              >
                {label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <FieldDescription>
            {off && reply !== "never" ? (
              <>
                {off}{" "}
                {tx("{link} to get answers here.", {
                  link: <Link to="/ai">{t("Turn it on")}</Link>,
                })}
              </>
            ) : (
              replyNote(reply, isGroupJid(chat), ai)
            )}
          </FieldDescription>
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-text`}>
            {t("Instructions for this chat")}
          </FieldLabel>
          <Textarea
            id={`${id}-text`}
            rows={5}
            maxLength={20_000}
            className="max-h-[30vh]"
            value={instructions}
            placeholder={
              isGroupJid(chat)
                ? t(
                    "This is our reseller group. Only answer questions about stock."
                  )
                : t(
                    "This is a reseller. Give the reseller price and answer informally."
                  )
            }
            onChange={(event) => setInstructions(event.target.value)}
          />
          <FieldDescription>
            {t(
              "The AI may repeat this in the chat, so leave out anything they shouldn't read."
            )}
          </FieldDescription>
        </Field>
        <Field>
          <FieldLabel id={`${id}-skills`}>{t("Extra skills")}</FieldLabel>
          {choices.length > 0 ? (
            <ToggleGroup
              aria-labelledby={`${id}-skills`}
              multiple
              variant="outline"
              size="sm"
              className="flex-wrap"
              value={chosen}
              onValueChange={setChosen}
            >
              {choices.map((skill) => (
                <ToggleGroupItem
                  key={skill.id}
                  value={skill.id}
                  className="max-w-full aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                >
                  <span className="truncate">{skill.name}</span>
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          ) : (
            <FieldDescription>
              {t("Skills that aren't used in all chats appear here.")}{" "}
              <Link to="/ai">{t("Manage skills")}</Link>
            </FieldDescription>
          )}
        </Field>
        <SubmitButton pending={save.isPending}>{t("Save")}</SubmitButton>
      </FieldGroup>
    </form>
  )
}
