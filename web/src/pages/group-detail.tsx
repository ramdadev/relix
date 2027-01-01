import { useQuery } from "@tanstack/react-query"
import {
  EllipsisIcon,
  LogOutIcon,
  MessageSquareIcon,
  RefreshCwIcon,
  UserPlusIcon,
} from "lucide-react"
import { useId, useState } from "react"
import { Link, useNavigate, useParams } from "react-router"

import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group"
import { ChatLabels } from "@/components/chat-label"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { ContactAvatar } from "@/components/contact-avatar"
import { CopyButton } from "@/components/copy-button"
import { Page } from "@/components/page"
import { PhoneListField } from "@/components/phone-list-field"
import { PhotoButton } from "@/components/photo-button"
import { QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ScrollArea } from "@/components/ui/scroll-area"
import { Switch } from "@/components/ui/switch"
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table"
import { Textarea } from "@/components/ui/textarea"
import { t } from "@/i18n"
import { devicePath, useDeviceId } from "@/lib/current-device"
import { formatPhone, jidUser, parsePhoneList } from "@/lib/format"
import { toProfileJpeg } from "@/lib/image"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Group, GroupParticipant } from "@/lib/types"

type SectionProps = { group: Group; isAdmin: boolean }

const personId = (person: GroupParticipant) => person.PhoneNumber || person.JID

function useGroupKeys(jid: string) {
  const deviceId = useDeviceId()
  return [keys.device(deviceId, "group", jid), keys.device(deviceId, "groups")]
}

export default function GroupDetailPage() {
  const deviceId = useDeviceId()
  const jid = useParams().jid!
  const device = useDeviceApi(deviceId)
  const navigate = useNavigate()
  const group = useQuery({
    queryKey: keys.device(deviceId, "group", jid),
    queryFn: () => device.group(jid),
  })
  const leave = useAction(() => device.leaveGroup(jid), {
    success: t("Left the group"),
    invalidate: [keys.device(deviceId, "groups")],
    onSuccess: () => navigate(devicePath(deviceId, "groups")),
  })

  const self = group.data?.Participants?.find(
    (person) => jidUser(personId(person)) === deviceId
  )
  // Some groups hide phone numbers, so this number may not be found in the
  // list. Leave the controls on then: WhatsApp rejects what isn't allowed.
  const isAdmin = !self || self.IsAdmin || self.IsSuperAdmin

  return (
    <Page
      title={group.data?.Name || t("Group")}
      description={
        group.data && !isAdmin
          ? t("This number isn't an admin here, so some settings are locked.")
          : undefined
      }
      actions={
        <>
          <Button
            variant="outline"
            render={
              <Link
                to={devicePath(deviceId, `inbox/${encodeURIComponent(jid)}`)}
              />
            }
            nativeButton={false}
          >
            <MessageSquareIcon data-icon="inline-start" />
            {t("Open chat")}
          </Button>
          <ConfirmDialog
            trigger={
              <Button variant="destructive">
                <LogOutIcon data-icon="inline-start" />
                {t("Leave")}
              </Button>
            }
            title={t("Leave this group?")}
            description={t("You'll need an invite to come back.")}
            action={t("Leave group")}
            onConfirm={() => leave.mutateAsync()}
          />
        </>
      }
    >
      <QueryState query={group} rows={5}>
        {(data) => (
          <div className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
            <div className="flex flex-col gap-4">
              <InfoCard
                key={`${data.Name}|${data.Topic}`}
                group={data}
                isAdmin={isAdmin}
              />
              <SettingsCard group={data} isAdmin={isAdmin} />
              {isAdmin && <InviteCard group={data} />}
            </div>
            <MembersCard group={data} isAdmin={isAdmin} />
          </div>
        )}
      </QueryState>
    </Page>
  )
}

function InfoCard({ group, isAdmin }: SectionProps) {
  const id = useId()
  const device = useDeviceApi(useDeviceId())
  const invalidate = useGroupKeys(group.JID)
  const [name, setName] = useState(group.Name)
  const [topic, setTopic] = useState(group.Topic)
  const canEdit = isAdmin || !group.IsLocked
  const changed = name.trim() !== group.Name || topic !== group.Topic

  const save = useAction(
    async () => {
      if (name.trim() !== group.Name) {
        await device.setGroupName(group.JID, name.trim())
      }
      if (topic !== group.Topic) {
        await device.setGroupDescription(group.JID, topic)
      }
    },
    { success: t("Group updated"), invalidate }
  )
  const icon = useAction(
    async (file: File) =>
      device.setGroupIcon(group.JID, await toProfileJpeg(file)),
    { success: t("Group photo updated") }
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Details")}</CardTitle>
        <CardAction>
          <PhotoButton
            pending={icon.isPending}
            disabled={!canEdit}
            onPick={(file) => icon.mutate(file)}
          >
            {t("Change photo")}
          </PhotoButton>
        </CardAction>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate()
          }}
        >
          <FieldGroup>
            <Field data-disabled={!canEdit || undefined}>
              <FieldLabel htmlFor={`${id}-name`}>{t("Name")}</FieldLabel>
              <Input
                id={`${id}-name`}
                value={name}
                maxLength={100}
                disabled={!canEdit}
                onChange={(event) => setName(event.target.value)}
                required
              />
            </Field>
            <Field data-disabled={!canEdit || undefined}>
              <FieldLabel htmlFor={`${id}-topic`}>
                {t("Description")}
              </FieldLabel>
              <Textarea
                id={`${id}-topic`}
                className="max-h-60"
                value={topic}
                disabled={!canEdit}
                onChange={(event) => setTopic(event.target.value)}
              />
            </Field>
            <SubmitButton
              className="self-start"
              pending={save.isPending}
              disabled={!canEdit || !changed || !name.trim()}
            >
              {t("Save")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </CardContent>
    </Card>
  )
}

function SettingsCard({ group, isAdmin }: SectionProps) {
  const id = useId()
  const device = useDeviceApi(useDeviceId())
  const update = useAction(
    (settings: { announce?: boolean; locked?: boolean }) =>
      device.setGroupSettings(group.JID, settings),
    { success: t("Setting saved"), invalidate: useGroupKeys(group.JID) }
  )
  const disabled = !isAdmin || update.isPending

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Permissions")}</CardTitle>
      </CardHeader>
      <CardContent>
        <FieldGroup>
          <Field orientation="horizontal" data-disabled={disabled || undefined}>
            <FieldLabel htmlFor={`${id}-announce`}>
              {t("Only admins can send messages")}
            </FieldLabel>
            <Switch
              id={`${id}-announce`}
              checked={group.IsAnnounce}
              disabled={disabled}
              onCheckedChange={(announce) => update.mutate({ announce })}
            />
          </Field>
          <Field orientation="horizontal" data-disabled={disabled || undefined}>
            <FieldContent>
              <FieldLabel htmlFor={`${id}-locked`}>
                {t("Only admins can edit group details")}
              </FieldLabel>
              <FieldDescription>
                {t("Name, photo and description.")}
              </FieldDescription>
            </FieldContent>
            <Switch
              id={`${id}-locked`}
              checked={group.IsLocked}
              disabled={disabled}
              onCheckedChange={(locked) => update.mutate({ locked })}
            />
          </Field>
        </FieldGroup>
      </CardContent>
    </Card>
  )
}

function InviteCard({ group }: { group: Group }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const queryKey = keys.device(deviceId, "invite", group.JID)
  const invite = useQuery({
    queryKey,
    queryFn: () => device.inviteLink(group.JID),
  })
  const reset = useAction(() => device.inviteLink(group.JID, true), {
    success: t("New invite link created"),
    invalidate: [queryKey],
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Invite link")}</CardTitle>
        <CardDescription>
          {t("Anyone with this link can join.")}
        </CardDescription>
        <CardAction>
          <ConfirmDialog
            trigger={
              <Button variant="outline" size="sm">
                <RefreshCwIcon data-icon="inline-start" />
                {t("Reset link")}
              </Button>
            }
            title={t("Reset the invite link?")}
            description={t("The current link stops working right away.")}
            action={t("Reset link")}
            onConfirm={() => reset.mutateAsync()}
          />
        </CardAction>
      </CardHeader>
      <CardContent>
        <QueryState query={invite} rows={1}>
          {({ link }) => (
            <InputGroup>
              <InputGroupInput
                aria-label={t("Invite link")}
                value={link}
                readOnly
              />
              <InputGroupAddon align="inline-end">
                <CopyButton value={link} label={t("Copy invite link")} />
              </InputGroupAddon>
            </InputGroup>
          )}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function MembersCard({ group, isAdmin }: SectionProps) {
  const people = group.Participants ?? []

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Members")}</CardTitle>
        <CardDescription>
          {t("{count} members", { count: people.length })}
        </CardDescription>
        {isAdmin && (
          <CardAction>
            <AddMembersDialog group={group} />
          </CardAction>
        )}
      </CardHeader>
      <ScrollArea className="flex max-h-128 flex-col px-(--card-spacing)">
        <Table>
          <TableBody>
            {people.map((person) => (
              <MemberRow
                key={person.JID}
                group={group}
                person={person}
                isAdmin={isAdmin}
              />
            ))}
          </TableBody>
        </Table>
      </ScrollArea>
    </Card>
  )
}

function MemberRow({
  group,
  person,
  isAdmin,
}: SectionProps & { person: GroupParticipant }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [confirming, setConfirming] = useState(false)
  const update = useAction(
    (action: "remove" | "promote" | "demote") =>
      device.updateParticipants(group.JID, action, [person.JID]),
    { success: t("Member updated"), invalidate: useGroupKeys(group.JID) }
  )

  const phone = personId(person)
  const isSelf = jidUser(phone) === deviceId
  const personIsAdmin = person.IsAdmin || person.IsSuperAdmin
  const number = person.DisplayName || formatPhone(phone)
  const name = person.Name || number

  return (
    <TableRow>
      <TableCell className="whitespace-normal tabular-nums">
        <div className="flex items-center gap-3">
          <ContactAvatar className="hidden sm:flex" size="sm" jid={phone} />
          <div className="flex min-w-0 flex-col gap-0.5">
            <span className="wrap-anywhere">
              {name}
              {isSelf && (
                <span className="text-muted-foreground"> {t("(you)")}</span>
              )}
            </span>
            {person.Name && (
              <span className="text-xs text-muted-foreground">{number}</span>
            )}
            <ChatLabels labels={person.Labels} />
          </div>
        </div>
      </TableCell>
      <TableCell className="text-right">
        {person.IsSuperAdmin ? (
          <Badge variant="success">{t("Owner")}</Badge>
        ) : (
          person.IsAdmin && <Badge variant="info">{t("Admin")}</Badge>
        )}
      </TableCell>
      <TableCell className="w-0">
        {isAdmin && !isSelf && !person.IsSuperAdmin && (
          <>
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("Actions for {name}", { name })}
                    disabled={update.isPending}
                  />
                }
              >
                <EllipsisIcon />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="min-w-44">
                <DropdownMenuGroup>
                  <DropdownMenuItem
                    onClick={() =>
                      update.mutate(personIsAdmin ? "demote" : "promote")
                    }
                  >
                    {personIsAdmin ? t("Remove as admin") : t("Make admin")}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => setConfirming(true)}
                  >
                    {t("Remove from group")}
                  </DropdownMenuItem>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
            <ConfirmDialog
              open={confirming}
              onOpenChange={setConfirming}
              title={t("Remove {name}?", { name })}
              description={t(
                "They'll see that they were removed from the group."
              )}
              action={t("Remove")}
              onConfirm={() => update.mutateAsync("remove")}
            />
          </>
        )}
      </TableCell>
    </TableRow>
  )
}

function AddMembersDialog({ group }: { group: Group }) {
  const device = useDeviceApi(useDeviceId())
  const [open, setOpen] = useState(false)
  const [people, setPeople] = useState("")
  const { valid, invalid } = parsePhoneList(people)
  const add = useAction(
    () => device.updateParticipants(group.JID, "add", valid),
    {
      success: t("Request sent to WhatsApp"),
      invalidate: useGroupKeys(group.JID),
      onSuccess: () => {
        setOpen(false)
        setPeople("")
      },
    }
  )

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" size="sm" />}>
        <UserPlusIcon data-icon="inline-start" />
        {t("Add")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Add members")}</DialogTitle>
          <DialogDescription>
            {t(
              "People whose privacy settings block group adds won't be added. Send them the invite link."
            )}
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            add.mutate()
          }}
        >
          <FieldGroup>
            <PhoneListField
              label={t("Phone numbers")}
              value={people}
              onChange={setPeople}
            />
            <SubmitButton
              pending={add.isPending}
              disabled={valid.length === 0 || invalid.length > 0}
            >
              {t("Add members")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
