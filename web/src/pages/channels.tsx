import { useQuery } from "@tanstack/react-query"
import { BellIcon, BellOffIcon, PlusIcon, RadioIcon } from "lucide-react"
import { useId, useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { ContactAvatar } from "@/components/contact-avatar"
import { Page } from "@/components/page"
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
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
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
import { useDeviceId } from "@/lib/current-device"
import { formatNumber } from "@/lib/format"
import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Newsletter } from "@/lib/types"

const channelName = (channel: Newsletter) =>
  channel.thread_metadata.name.text || "Unnamed channel"

const followers = (channel: Newsletter) =>
  `${formatNumber(Number(channel.thread_metadata.subscribers_count))} followers`

export default function ChannelsPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const channels = useQuery({
    queryKey: keys.device(deviceId, "channels"),
    queryFn: device.newsletters,
  })

  return (
    <Page
      title="Channels"
      description="WhatsApp channels this number follows."
      actions={<FollowDialog />}
    >
      <QueryState query={channels}>
        {(items) =>
          items.length === 0 ? (
            <EmptyState
              icon={RadioIcon}
              title="Not following any channels"
              description="Follow one with its channel ID."
            />
          ) : (
            <ItemGroup className="grid grid-cols-1 xl:grid-cols-2">
              {items.map((channel) => (
                <ChannelItem key={channel.id} channel={channel} />
              ))}
            </ItemGroup>
          )
        }
      </QueryState>
    </Page>
  )
}

function ChannelItem({ channel }: { channel: Newsletter }) {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const invalidate = [keys.device(deviceId, "channels")]
  const muted = channel.viewer_metadata?.mute === "on"

  const mute = useAction(() => device.muteNewsletter(channel.id, !muted), {
    success: muted ? "Channel unmuted" : "Channel muted",
    invalidate,
  })
  const unfollow = useAction(() => device.followNewsletter(channel.id, false), {
    success: "Channel unfollowed",
    invalidate,
  })

  return (
    <Item variant="outline" className="bg-card">
      <ItemMedia>
        <ContactAvatar
          jid={channel.id}
          name={channelName(channel)}
          icon={RadioIcon}
        />
      </ItemMedia>
      <ItemContent className="min-w-44">
        <ItemTitle>
          {channelName(channel)}
          {channel.thread_metadata.verification === "verified" && (
            <Badge variant="info">Verified</Badge>
          )}
        </ItemTitle>
        <ItemDescription className="line-clamp-2">
          {followers(channel)}
          {channel.thread_metadata.description.text &&
            ` · ${channel.thread_metadata.description.text}`}
        </ItemDescription>
      </ItemContent>
      <ItemActions>
        <SubmitButton
          type="button"
          variant="outline"
          size="sm"
          icon={muted ? BellIcon : BellOffIcon}
          pending={mute.isPending}
          onClick={() => mute.mutate()}
        >
          {muted ? "Unmute" : "Mute"}
        </SubmitButton>
        <ConfirmDialog
          trigger={
            <Button variant="outline" size="sm">
              Unfollow
            </Button>
          }
          title={`Unfollow ${channelName(channel)}?`}
          description="You'll stop getting its updates."
          action="Unfollow"
          onConfirm={() => unfollow.mutateAsync()}
        />
      </ItemActions>
    </Item>
  )
}

function FollowDialog() {
  const id = useId()
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const [open, setOpen] = useState(false)
  const [jid, setJid] = useState("")
  const [channel, setChannel] = useState<Newsletter>()

  const lookUp = useAction(() => device.newsletter(jid.trim()), {
    onSuccess: setChannel,
  })
  const follow = useAction(() => device.followNewsletter(jid.trim(), true), {
    success: "Channel followed",
    invalidate: [keys.device(deviceId, "channels")],
    onSuccess: () => {
      setOpen(false)
      setJid("")
      setChannel(undefined)
    },
  })

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <PlusIcon data-icon="inline-start" />
        Follow channel
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Follow a channel</DialogTitle>
          <DialogDescription>
            Look the channel up first to check it&apos;s the right one.
          </DialogDescription>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (channel) follow.mutate()
            else lookUp.mutate()
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor={id}>Channel ID</FieldLabel>
              <Input
                id={id}
                placeholder="120363000000000001@newsletter"
                pattern="\d+@newsletter"
                title="Digits followed by @newsletter"
                value={jid}
                onChange={(event) => {
                  setJid(event.target.value)
                  setChannel(undefined)
                }}
                required
              />
              <FieldDescription>
                It ends in @newsletter. Invite links don&apos;t work here.
              </FieldDescription>
            </Field>
            {channel && (
              <Item variant="muted">
                <ItemContent>
                  <ItemTitle>{channelName(channel)}</ItemTitle>
                  <ItemDescription>{followers(channel)}</ItemDescription>
                </ItemContent>
              </Item>
            )}
            <SubmitButton pending={lookUp.isPending || follow.isPending}>
              {channel ? "Follow" : "Look up"}
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
