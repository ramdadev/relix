import { useQuery } from "@tanstack/react-query"
import {
  BanIcon,
  EyeIcon,
  MessageSquareIcon,
  SearchIcon,
  ShieldCheckIcon,
} from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { Page } from "@/components/page"
import { PhoneListField } from "@/components/phone-list-field"
import { ContactList } from "@/components/contact-list"
import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState, QueryState } from "@/components/query-state"
import { RecipientField } from "@/components/recipient-field"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t } from "@/i18n"
import { devicePath, useDeviceId } from "@/lib/current-device"
import {
  formatPhone,
  formatTime,
  normalizeRecipient,
  parsePhoneList,
  recipientError,
  toJid,
} from "@/lib/format"
import { useLive } from "@/lib/live"
import { keys, useAction, useDeviceApi } from "@/lib/queries"

export default function ContactsPage() {
  return (
    <Page
      title={t("Contacts")}
      description={t("Your contacts, who's on WhatsApp, and blocked numbers.")}
    >
      <ContactList deviceId={useDeviceId()} />
      <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3">
        <CheckNumbers />
        <LookUp />
        <Blocked />
      </div>
    </Page>
  )
}

function CheckNumbers() {
  const device = useDeviceApi(useDeviceId())
  const [phones, setPhones] = useState("")
  const { valid, invalid } = parsePhoneList(phones)
  const check = useAction(() => device.checkPhones(valid))

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Check numbers")}</CardTitle>
        <CardDescription>
          {t("See which numbers are on WhatsApp.")}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        <form
          onSubmit={(event) => {
            event.preventDefault()
            check.mutate()
          }}
        >
          <FieldGroup>
            <PhoneListField
              label={t("Phone numbers")}
              contacts={false}
              value={phones}
              onChange={setPhones}
            />
            <SubmitButton
              className="self-start"
              icon={SearchIcon}
              pending={check.isPending}
              disabled={valid.length === 0 || invalid.length > 0}
            >
              {t("Check")}
            </SubmitButton>
          </FieldGroup>
        </form>
        {check.data && (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("Number")}</TableHead>
                <TableHead>{t("On WhatsApp")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {check.data.map((result) => (
                <TableRow key={result.phone}>
                  <TableCell className="tabular-nums">
                    {formatPhone(normalizeRecipient(result.phone))}
                  </TableCell>
                  <TableCell>
                    {result.is_on_whatsapp ? (
                      <Badge variant="success">{t("Yes")}</Badge>
                    ) : (
                      <Badge variant="outline">{t("No")}</Badge>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

function LookUp() {
  const device = useDeviceApi(useDeviceId())
  const [phone, setPhone] = useState("")
  const lookUp = useAction((target: string) => device.contactInfo(target))
  const contact = lookUp.data?.[0]

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Look up")}</CardTitle>
        <CardDescription>
          {t("Photo and online status of one person.")}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-6">
        <form
          onSubmit={(event) => {
            event.preventDefault()
            lookUp.mutate(normalizeRecipient(phone))
          }}
        >
          <FieldGroup>
            <RecipientField
              label={t("Phone number")}
              only="person"
              value={phone}
              onChange={setPhone}
            />
            <SubmitButton
              className="self-start"
              icon={SearchIcon}
              pending={lookUp.isPending}
              disabled={!!recipientError(phone)}
            >
              {t("Look up")}
            </SubmitButton>
          </FieldGroup>
        </form>
        {contact && (
          <ContactItem
            key={contact.phone}
            phone={contact.phone}
            picture={contact.picture_url}
          />
        )}
      </CardContent>
    </Card>
  )
}

function ContactItem({ phone, picture }: { phone: string; picture?: string }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const presence = useLive((live) => live.presence[deviceId]?.[phone])
  const watch = useAction(() => device.subscribePresence(phone), {
    success: t("Watching for online status"),
  })
  const block = useAction(() => device.setBlocked(phone, true), {
    success: t("Number blocked"),
    invalidate: [keys.device(deviceId, "blocklist")],
  })

  const status = presence
    ? t(presence.available ? "Online since {time}" : "Offline since {time}", {
        time: formatTime(presence.time),
      })
    : watch.isSuccess
      ? t("Waiting for an update. Some people hide this.")
      : t("Online status unknown")

  return (
    <Item variant="muted">
      <ItemMedia>
        <ContactAvatar size="lg" jid={phone} name={phone} src={picture} />
      </ItemMedia>
      <ItemContent className="min-w-44">
        <ItemTitle className="tabular-nums">{formatPhone(phone)}</ItemTitle>
        <ItemDescription>{status}</ItemDescription>
      </ItemContent>
      <ItemActions className="flex-wrap">
        <SubmitButton
          type="button"
          variant="outline"
          size="sm"
          icon={EyeIcon}
          pending={watch.isPending}
          onClick={() => watch.mutate()}
        >
          {t("Watch status")}
        </SubmitButton>
        <Button
          variant="outline"
          size="sm"
          render={
            <Link
              to={devicePath(
                deviceId,
                `inbox/${encodeURIComponent(toJid(phone))}`
              )}
            />
          }
          nativeButton={false}
        >
          <MessageSquareIcon data-icon="inline-start" />
          {t("Send message")}
        </Button>
        <ConfirmDialog
          trigger={
            <Button variant="destructive" size="sm">
              <BanIcon data-icon="inline-start" />
              {t("Block")}
            </Button>
          }
          title={t("Block {name}?", { name: formatPhone(phone) })}
          description={t("They won't be able to message or call this number.")}
          action={t("Block")}
          onConfirm={() => block.mutateAsync()}
        />
      </ItemActions>
    </Item>
  )
}

function Blocked() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const queryKey = keys.device(deviceId, "blocklist")
  const blocked = useQuery({
    queryKey,
    queryFn: device.blocklist,
    select: (data) => data.blocked,
  })
  const unblock = useAction(
    (phone: string) => device.setBlocked(phone, false),
    { success: t("Number unblocked"), invalidate: [queryKey] }
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Blocked")}</CardTitle>
        <CardDescription>
          {t("These numbers can't message or call you.")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={blocked}>
          {(phones) =>
            phones.length === 0 ? (
              <EmptyState
                icon={ShieldCheckIcon}
                title={t("No blocked numbers")}
                description={t("Look someone up to block them.")}
              />
            ) : (
              <ItemGroup>
                {phones.map((phone) => (
                  <Item key={phone} variant="outline">
                    <ItemContent>
                      <ItemTitle className="tabular-nums">
                        {formatPhone(phone)}
                      </ItemTitle>
                    </ItemContent>
                    <ItemActions>
                      <SubmitButton
                        type="button"
                        variant="outline"
                        size="sm"
                        pending={
                          unblock.isPending && unblock.variables === phone
                        }
                        onClick={() => unblock.mutate(phone)}
                      >
                        {t("Unblock")}
                      </SubmitButton>
                    </ItemActions>
                  </Item>
                ))}
              </ItemGroup>
            )
          }
        </QueryState>
      </CardContent>
    </Card>
  )
}
