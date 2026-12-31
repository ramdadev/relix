import {
  Item,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { splitLinks } from "@/lib/links"
import { splitMentions } from "@/lib/mentions"
import { useDeviceApi } from "@/lib/queries"
import type { ChatMessage } from "@/lib/types"

/** A text whose web addresses can be clicked, with the names of tagged people. */
export function LinkedText({
  text,
  mentions,
  end,
}: {
  text: string
  mentions?: ChatMessage["mentions"]
  end?: number
}) {
  return splitLinks(text, end).map(({ text, url }, index) =>
    url ? (
      <a
        key={index}
        href={url}
        target="_blank"
        rel="noopener noreferrer"
        className="underline underline-offset-2 hover:no-underline"
      >
        {text}
      </a>
    ) : (
      splitMentions(text, mentions).map(({ text, tagged }, part) =>
        tagged ? (
          <span key={`${index}-${part}`} className="font-semibold">
            {text}
          </span>
        ) : (
          text
        )
      )
    )
  )
}

/** What the sender's app says about a link. The address is ours, as the rest can't be trusted. */
export function LinkPreview({
  deviceId,
  id,
  link,
}: {
  deviceId: string
  id: string
  link: NonNullable<ChatMessage["link"]>
}) {
  const device = useDeviceApi(deviceId)
  return (
    <Item
      size="xs"
      className="max-w-sm flex-nowrap bg-current/10 text-current [a]:hover:bg-current/15"
      render={<a href={link.url} target="_blank" rel="noopener noreferrer" />}
    >
      {link.has_image && (
        <ItemMedia
          variant="image"
          className="size-14 rounded-sm group-data-[size=xs]/item:size-14 group-data-[size=xs]/item:rounded-sm"
        >
          <img src={device.linkImageUrl(id)} alt="" loading="lazy" />
        </ItemMedia>
      )}
      <ItemContent className="min-w-0">
        {link.title && (
          <ItemTitle className="line-clamp-2 w-auto">{link.title}</ItemTitle>
        )}
        {link.description && (
          <ItemDescription className="line-clamp-2 text-xs text-current">
            {link.description}
          </ItemDescription>
        )}
        <span className="truncate text-xs opacity-80">
          {new URL(link.url).host}
        </span>
      </ItemContent>
    </Item>
  )
}
