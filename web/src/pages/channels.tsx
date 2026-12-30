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
import { t } from "@/i18n"
import { useDeviceId } from "@/lib/current-device"

import { keys, useAction, useDeviceApi } from "@/lib/queries"
import type { Newsletter } from "@/lib/types"

const channelName = (channel: Newsletter) =>
  channel.thread_metadata.name.text || t("Unnamed channel")

const followers = (channel: Newsletter) =>
  t("{count} followers", {
    count: Number(channel.thread_metadata.subscribers_count),
  })

export default function ChannelsPage() {
  const deviceId = useDeviceId()
  const device = useDeviceApi(deviceId)
  const channels = useQuery({
    queryKey: keys.device(deviceId, "channels"),
    queryFn: device.newsletters,
  })

  return (
    <Page
      title={t("Channels")}
      description={t("WhatsApp channels this number follows.")}
      actions={<FollowDialog />}
    >
      <QueryState query={channels}>
        {(items) =>
          items.length === 0 ? (
            <EmptyState
              icon={RadioIcon}
              title={t("Not following any channels")}
              description={t("Follow one with its channel ID.")}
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
    success: muted ? t("Channel unmuted") : t("Channel muted"),
    invalidate,
  })
  const unfollow = useAction(() => device.followNewsletter(channel.id, false), {
    success: t("Channel unfollowed"),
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
            <Badge variant="info">{t("Verified")}</Badge>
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
          {muted ? t("Unmute") : t("Mute")}
        </SubmitButton>
        <ConfirmDialog
          trigger={
            <Button variant="outline" size="sm">
              {t("Unfollow")}
            </Button>
          }
          title={t("Unfollow {name}?", { name: channelName(channel) })}
          description={t("You'll stop getting its updates.")}
          action={t("Unfollow")}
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
    success: t("Channel followed"),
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
        {t("Follow channel")}
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Follow a channel")}</DialogTitle>
          <DialogDescription>
            {t("Look the channel up first to check it's the right one.")}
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
              <FieldLabel htmlFor={id}>{t("Channel ID")}</FieldLabel>
              <Input
                id={id}
                placeholder="120363000000000001@newsletter"
                pattern="\d+@newsletter"
                title={t("Digits followed by @newsletter")}
                value={jid}
                onChange={(event) => {
                  setJid(event.target.value)
                  setChannel(undefined)
                }}
                required
              />
              <FieldDescription>
                {t("It ends in @newsletter. Invite links don't work here.")}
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
              {channel ? t("Follow") : t("Look up")}
            </SubmitButton>
          </FieldGroup>
        </form>
      </DialogContent>
    </Dialog>
  )
}
