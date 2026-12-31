import { SendIcon } from "lucide-react"
import { useState } from "react"
import { useSearchParams } from "react-router"

import { MESSAGE_TYPES, type SendFn } from "@/components/message-types"
import { Page } from "@/components/page"
import { RecipientField } from "@/components/recipient-field"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { FieldGroup } from "@/components/ui/field"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"
import { isGroupJid, normalizeRecipient, recipientError } from "@/lib/format"
import { useAction, useDeviceApi } from "@/lib/queries"

export default function SendPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [params, setParams] = useSearchParams()
  const [to, setTo] = useState(params.get("to") ?? "")
  const [formKey, setFormKey] = useState(0)

  const type =
    MESSAGE_TYPES.find((item) => item.value === params.get("type")) ??
    MESSAGE_TYPES[0]
  const recipient = normalizeRecipient(to)
  const invalid =
    !!recipientError(to) || (type.groupOnly && !isGroupJid(recipient))

  const send = useAction((run: SendFn) => run(device, recipient), {
    success: t("Message sent"),
    onSuccess: () => setFormKey((key) => key + 1),
  })

  return (
    <Page
      title={t("Send message")}
      description={t("Send one message to a person or a group.")}
    >
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-[13rem_minmax(0,1fr)]">
        <ToggleGroup
          aria-label={t("Message type")}
          variant="outline"
          className="w-full flex-wrap lg:flex-col lg:items-stretch"
          value={[type.value]}
          onValueChange={([value]) => {
            if (!value) return
            setParams(
              (current) => {
                current.set("type", value)
                return current
              },
              { replace: true }
            )
          }}
        >
          {MESSAGE_TYPES.map(({ value, label, icon: Icon, experimental }) => (
            <ToggleGroupItem
              key={value}
              value={value}
              className="bg-card aria-pressed:bg-primary aria-pressed:text-primary-foreground lg:justify-start"
            >
              <Icon data-icon="inline-start" />
              {label}
              {experimental && (
                <Badge variant="warning" className="lg:ml-auto">
                  {t("Experimental")}
                </Badge>
              )}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              {type.label}
              {type.experimental && (
                <Badge variant="warning">{t("Experimental")}</Badge>
              )}
            </CardTitle>
            <CardDescription>{type.description}</CardDescription>
          </CardHeader>
          <CardContent>
            <FieldGroup>
              <RecipientField
                value={to}
                onChange={setTo}
                only={type.groupOnly ? "group" : undefined}
              />
              <type.Form
                key={`${type.value}-${formKey}`}
                submit={(run) => send.mutate(run)}
                footer={({ disabled } = {}) => (
                  <SubmitButton
                    className="self-start"
                    icon={SendIcon}
                    pending={send.isPending}
                    disabled={invalid || disabled}
                  >
                    {t("Send")}
                  </SubmitButton>
                )}
              />
            </FieldGroup>
          </CardContent>
        </Card>
      </div>
    </Page>
  )
}
