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
import { t } from "@/i18n"
import { devicePath, useDeviceId } from "@/lib/current-device"
import { parsePhoneList } from "@/lib/format"
import { keys, useAction, useDeviceApi, useGroups } from "@/lib/queries"
import type { Group } from "@/lib/types"

function memberCount(group: Group) {
  const count = group.ParticipantCount || (group.Participants?.length ?? 0)
  return t("{count} members", { count })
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
      title={t("Groups")}
      description={t("Groups this number has joined.")}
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
                title={t("No groups yet")}
                description={t("Create one, or join with an invite link.")}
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
                label={t("Search groups")}
                value={search}
                onChange={setSearch}
              />
              {visible.length === 0 ? (
                <EmptyState
                  icon={SearchIcon}
                  title={t("No matches")}
                  description={t("Try another group name.")}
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
                        <ItemTitle>
                          {group.Name || t("Unnamed group")}
                        </ItemTitle>
                        <ItemDescription className="line-clamp-1">
                          {group.Topic || t("No description")}
                        </ItemDescription>
                      </ItemContent>
                      <ItemActions>
                        {group.IsAnnounce && (
                          <Badge variant="outline">{t("Admins only")}</Badge>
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
    success: t("Group created"),
    invalidate: [keys.device(deviceId, "groups")],
    onSuccess: (group) => navigate(groupPath(deviceId, group.JID)),
  })

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon data-icon="inline-start" />
        {t("New group")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("New group")}</DialogTitle>
          <DialogDescription>
            {t("This number becomes the group's admin.")}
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
              <FieldLabel htmlFor={id}>{t("Name")}</FieldLabel>
              <Input
                id={id}
                value={name}
                maxLength={100}
                onChange={(event) => setName(event.target.value)}
                required
              />
            </Field>
            <PhoneListField
              label={t("Members")}
              value={people}
              onChange={setPeople}
            />
            <SubmitButton
              pending={create.isPending}
              disabled={
                !name.trim() || valid.length === 0 || invalid.length > 0
              }
            >
              {t("Create group")}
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
    success: t("Joined the group"),
    invalidate: [keys.device(deviceId, "groups")],
    onSuccess: ({ jid }) => navigate(groupPath(deviceId, jid)),
  })

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button variant="outline" />}>
        <LinkIcon data-icon="inline-start" />
        {t("Join with link")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Join a group")}</DialogTitle>
          <DialogDescription>
            {t("Paste the group's invite link.")}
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
              <FieldLabel htmlFor={id}>{t("Invite link")}</FieldLabel>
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
              {t("Join group")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
