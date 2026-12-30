import { useMutation } from "@tanstack/react-query"
import { CircleAlertIcon, SendHorizontalIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Bubble, BubbleContent, BubbleGroup } from "@/components/ui/bubble"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { FieldDescription } from "@/components/ui/field"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@/components/ui/input-group"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Spinner } from "@/components/ui/spinner"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import type { AiMessage } from "@/lib/types"
import type { CurrentAi } from "@/pages/ai/draft"

export function TryCard({ current }: { current: CurrentAi }) {
  const [messages, setMessages] = useState<AiMessage[]>([])
  const [text, setText] = useState("")
  const end = useRef<HTMLDivElement>(null)

  const ask = useMutation({
    mutationFn: (conversation: AiMessage[]) =>
      api.testAi(current.change, conversation),
    onSuccess: ({ reply }, conversation) =>
      setMessages([...conversation, { role: "assistant", content: reply }]),
    onError: (_, conversation) => {
      // Nothing was answered, so the question goes back to be tried again.
      setMessages(conversation.slice(0, -1))
      setText(conversation[conversation.length - 1].content)
    },
  })

  useEffect(() => {
    if (messages.length > 0) end.current?.scrollIntoView({ block: "nearest" })
  }, [messages])

  const ready = current.ready && text.trim() !== "" && !ask.isPending

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Try it")}</CardTitle>
        <CardDescription>
          {t(
            "Uses the settings on this page, saved or not, and the skills for all chats. Nothing is sent to WhatsApp, but your provider counts it as usage."
          )}
        </CardDescription>
        {messages.length > 0 && (
          <CardAction>
            <Button
              variant="ghost"
              size="sm"
              disabled={ask.isPending}
              onClick={() => {
                setMessages([])
                ask.reset()
              }}
            >
              {t("Clear")}
            </Button>
          </CardAction>
        )}
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {messages.length > 0 && (
          <ScrollArea className="*:data-[slot=scroll-area-viewport]:max-h-96">
            <BubbleGroup
              role="log"
              aria-label={t("Test conversation")}
              className="px-3"
            >
              {messages.map((message, index) => (
                <Bubble
                  key={index}
                  align={message.role === "user" ? "start" : "end"}
                  variant={message.role === "user" ? "muted" : "default"}
                  tail
                >
                  <BubbleContent className="whitespace-pre-wrap">
                    {message.content}
                  </BubbleContent>
                </Bubble>
              ))}
              {ask.isPending && (
                <Bubble align="end" variant="muted" tail>
                  <BubbleContent>
                    <Spinner aria-label={t("Waiting for the reply")} />
                  </BubbleContent>
                </Bubble>
              )}
            </BubbleGroup>
            <div ref={end} />
          </ScrollArea>
        )}
        {ask.isError && (
          <Alert variant="destructive">
            <CircleAlertIcon />
            <AlertTitle>{t("No reply")}</AlertTitle>
            <AlertDescription className="break-words">
              {ask.error.message}
            </AlertDescription>
          </Alert>
        )}
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!ready) return
            const next: AiMessage[] = [
              ...messages,
              { role: "user", content: text.trim() },
            ]
            setMessages(next)
            setText("")
            ask.mutate(next)
          }}
        >
          <InputGroup>
            <InputGroupInput
              aria-label={t("Test message")}
              placeholder={t("Write as if you were a customer")}
              autoComplete="off"
              value={text}
              disabled={!current.ready}
              onChange={(event) => setText(event.target.value)}
            />
            <InputGroupAddon align="inline-end">
              <InputGroupButton
                type="submit"
                variant="default"
                size="icon-xs"
                aria-label={t("Send test message")}
                disabled={!ready}
              >
                <SendHorizontalIcon />
              </InputGroupButton>
            </InputGroupAddon>
          </InputGroup>
        </form>
        {!current.ready && (
          <FieldDescription>
            {t("Enter an API key and a model to try it.")}
          </FieldDescription>
        )}
      </CardContent>
    </Card>
  )
}
