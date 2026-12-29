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
    success: "Left the group",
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
      title={group.data?.Name || "Group"}
      description={
        group.data && !isAdmin
          ? "This number isn't an admin here, so some settings are locked."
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
            Open chat
          </Button>
          <ConfirmDialog
            trigger={
              <Button variant="destructive">
                <LogOutIcon data-icon="inline-start" />
                Leave
              </Button>
            }
            title="Leave this group?"
            description="You'll need an invite to come back."
            action="Leave group"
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
    { success: "Group updated", invalidate }
  )
  const icon = useAction(
    async (file: File) =>
      device.setGroupIcon(group.JID, await toProfileJpeg(file)),
    { success: "Group photo updated" }
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>Details</CardTitle>
        <CardAction>
          <PhotoButton
            pending={icon.isPending}
            disabled={!canEdit}
            onPick={(file) => icon.mutate(file)}
          >
            Change photo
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
              <FieldLabel htmlFor={`${id}-name`}>Name</FieldLabel>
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
              <FieldLabel htmlFor={`${id}-topic`}>Description</FieldLabel>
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
              Save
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
    { success: "Setting saved", invalidate: useGroupKeys(group.JID) }
  )
  const disabled = !isAdmin || update.isPending

  return (
    <Card>
      <CardHeader>
        <CardTitle>Permissions</CardTitle>
      </CardHeader>
      <CardContent>
        <FieldGroup>
          <Field orientation="horizontal" data-disabled={disabled || undefined}>
            <FieldLabel htmlFor={`${id}-announce`}>
              Only admins can send messages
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
                Only admins can edit group details
              </FieldLabel>
              <FieldDescription>Name, photo and description.</FieldDescription>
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
    success: "New invite link created",
    invalidate: [queryKey],
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>Invite link</CardTitle>
        <CardDescription>Anyone with this link can join.</CardDescription>
        <CardAction>
          <ConfirmDialog
            trigger={
              <Button variant="outline" size="sm">
                <RefreshCwIcon data-icon="inline-start" />
                Reset
              </Button>
            }
            title="Reset the invite link?"
            description="The current link stops working right away."
            action="Reset link"
            onConfirm={() => reset.mutateAsync()}
          />
        </CardAction>
      </CardHeader>
      <CardContent>
        <QueryState query={invite} rows={1}>
          {({ link }) => (
            <InputGroup>
              <InputGroupInput aria-label="Invite link" value={link} readOnly />
              <InputGroupAddon align="inline-end">
                <CopyButton value={link} label="Copy invite link" />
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
        <CardTitle>Members</CardTitle>
        <CardDescription>
          {people.length} {people.length === 1 ? "person" : "people"}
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
    { success: "Member updated", invalidate: useGroupKeys(group.JID) }
  )

  const phone = personId(person)
  const isSelf = jidUser(phone) === deviceId
  const personIsAdmin = person.IsAdmin || person.IsSuperAdmin
  const name = person.DisplayName || formatPhone(phone)

  return (
    <TableRow>
      <TableCell className="tabular-nums">
        <div className="flex items-center gap-3">
          <ContactAvatar
            className="hidden sm:flex"
            size="sm"
            jid={phone}
            name={name}
          />
          <span>
            {name}
            {isSelf && <span className="text-muted-foreground"> (you)</span>}
          </span>
        </div>
      </TableCell>
      <TableCell className="text-right">
        {person.IsSuperAdmin ? (
          <Badge variant="success">Owner</Badge>
        ) : (
          person.IsAdmin && <Badge variant="info">Admin</Badge>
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
                    aria-label={`Actions for ${name}`}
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
                    {personIsAdmin ? "Remove as admin" : "Make admin"}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => setConfirming(true)}
                  >
                    Remove from group
                  </DropdownMenuItem>
                </DropdownMenuGroup>
              </DropdownMenuContent>
            </DropdownMenu>
            <ConfirmDialog
              open={confirming}
              onOpenChange={setConfirming}
              title={`Remove ${name}?`}
              description="They'll see that they were removed from the group."
              action="Remove"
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
      success: "Request sent to WhatsApp",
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
        Add
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add members</DialogTitle>
          <DialogDescription>
            People whose privacy settings block group adds won&apos;t be added.
            Send them the invite link.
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
              label="Phone numbers"
              value={people}
              onChange={setPeople}
            />
            <SubmitButton
              pending={add.isPending}
              disabled={valid.length === 0 || invalid.length > 0}
            >
              Add members
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
