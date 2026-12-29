import { LinkIcon, PlusIcon, SearchIcon, UsersIcon } from "lucide-react"
import { useId, useState } from "react"
import { Link, useNavigate } from "react-router"

import { SearchField } from "@/components/search-field"
import { Page } from "@/components/page"
import { PhoneListField } from "@/components/phone-list-field"
import { ContactAvatar } from "@/components/contact-avatar"
import { EmptyState, QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { devicePath, useDeviceId } from "@/lib/current-device"
import { formatNumber, parsePhoneList } from "@/lib/format"
import { keys, useAction, useDeviceApi, useGroups } from "@/lib/queries"
import type { Group } from "@/lib/types"

function memberCount(group: Group) {
  const count = group.ParticipantCount || (group.Participants?.length ?? 0)
  return `${formatNumber(count)} ${count === 1 ? "member" : "members"}`
}

const groupPath = (deviceId: string, jid: string) =>
  devicePath(deviceId, `groups/${encodeURIComponent(jid)}`)

export default function GroupsPage() {
  const deviceId = useDeviceId()
  const groups = useGroups(deviceId)
  const [search, setSearch] = useState("")
  const term = search.trim().toLowerCase()

  return (
    <Page
      title="Groups"
      description="Groups this number has joined."
      actions={
        <>
          <JoinGroupDialog />
          <CreateGroupDialog />
        </>
      }
    >
      <QueryState query={groups} rows={5}>
        {(items) => {
          if (items.length === 0) {
            return (
              <EmptyState
                icon={UsersIcon}
                title="No groups yet"
                description="Create one, or join with an invite link."
              />
            )
          }
          const visible = items.filter((group) =>
            group.Name.toLowerCase().includes(term)
          )
          return (
            <>
              <SearchField
                className="max-w-sm"
                label="Search groups"
                value={search}
                onChange={setSearch}
              />
              {visible.length === 0 ? (
                <EmptyState
                  icon={SearchIcon}
                  title="No matches"
                  description="Try another group name."
                />
              ) : (
                <ItemGroup className="grid grid-cols-1 lg:grid-cols-2 2xl:grid-cols-3">
                  {visible.map((group) => (
                    <Item
                      key={group.JID}
                      variant="outline"
                      className="content-start items-start bg-card"
                      render={<Link to={groupPath(deviceId, group.JID)} />}
                    >
                      <ItemMedia>
                        <ContactAvatar
                          jid={group.JID}
                          name={group.Name}
                          icon={UsersIcon}
                        />
                      </ItemMedia>
                      <ItemContent className="min-w-44">
                        <ItemTitle>{group.Name || "Unnamed group"}</ItemTitle>
                        <ItemDescription className="line-clamp-1">
                          {group.Topic || "No description"}
                        </ItemDescription>
                      </ItemContent>
                      <ItemActions>
                        {group.IsAnnounce && (
                          <Badge variant="outline">Admins only</Badge>
                        )}
                        <Badge variant="secondary">{memberCount(group)}</Badge>
                      </ItemActions>
                    </Item>
                  ))}
                </ItemGroup>
              )}
            </>
          )
        }}
      </QueryState>
    </Page>
  )
}

function CreateGroupDialog() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState("")
  const [people, setPeople] = useState("")
  const { valid, invalid } = parsePhoneList(people)

  const create = useAction(() => device.createGroup(name.trim(), valid), {
    success: "Group created",
    invalidate: [keys.device(deviceId, "groups")],
    onSuccess: (group) => navigate(groupPath(deviceId, group.JID)),
  })

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon data-icon="inline-start" />
        New group
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New group</DialogTitle>
          <DialogDescription>
            This number becomes the group&apos;s admin.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            create.mutate()
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={id}>Name</FieldLabel>
              <Input
                id={id}
                value={name}
                maxLength={100}
                onChange={(event) => setName(event.target.value)}
                required
              />
            </Field>
            <PhoneListField
              label="Members"
              value={people}
              onChange={setPeople}
            />
            <SubmitButton
              pending={create.isPending}
              disabled={
                !name.trim() || valid.length === 0 || invalid.length > 0
              }
            >
              Create group
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function JoinGroupDialog() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [link, setLink] = useState("")

  const join = useAction(() => device.joinGroup(link.trim()), {
    success: "Joined the group",
    invalidate: [keys.device(deviceId, "groups")],
    onSuccess: ({ jid }) => navigate(groupPath(deviceId, jid)),
  })

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" />}>
        <LinkIcon data-icon="inline-start" />
        Join with link
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Join a group</DialogTitle>
          <DialogDescription>
            Paste the group&apos;s invite link.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            join.mutate()
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={id}>Invite link</FieldLabel>
              <Input
                id={id}
                type="url"
                placeholder="https://chat.whatsapp.com/…"
                value={link}
                onChange={(event) => setLink(event.target.value)}
                required
              />
            </Field>
            <SubmitButton pending={join.isPending} disabled={!link.trim()}>
              Join group
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
