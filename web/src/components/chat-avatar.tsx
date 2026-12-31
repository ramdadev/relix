import { useQuery } from "@tanstack/react-query"
import { UsersIcon } from "lucide-react"
import { useEffect, useRef, useState } from "react"

import { ContactAvatar } from "@/components/contact-avatar"
import { deviceApi } from "@/lib/api"
import { isGroupJid } from "@/lib/format"
import { keys } from "@/lib/queries"

const PHOTO_LIFETIME = 60 * 60_000
/** Long enough to skip the chats that only fly by while scrolling. */
const SETTLE_MS = 250

/** Requests in a row, so a slow answer for a photo never holds up the messages. */
let line: Promise<unknown> = Promise.resolve()

function loadPhoto(deviceId: string, chat: string, signal: AbortSignal) {
  const request = line.then(() => {
    signal.throwIfAborted()
    return deviceApi(deviceId).photo(chat)
  })
  line = request.catch(() => {})
  return request
}

const hasPhoto = (chat: string) => /@(s\.whatsapp\.net|lid|g\.us)$/.test(chat)

/** The WhatsApp photo of a chat, asked for once it is on screen. Until then, and without one, an icon. */
export function ChatAvatar({
  deviceId,
  chat,
  ...props
}: Omit<React.ComponentProps<typeof ContactAvatar>, "jid" | "src" | "icon"> & {
  deviceId: string
  chat: string
}) {
  const element = useRef<HTMLSpanElement>(null)
  const [seen, setSeen] = useState(false)

  useEffect(() => {
    if (seen || !element.current) return
    let timer: number | undefined
    const observer = new IntersectionObserver(([entry]) => {
      window.clearTimeout(timer)
      if (entry.isIntersecting) {
        timer = window.setTimeout(() => setSeen(true), SETTLE_MS)
      }
    })
    observer.observe(element.current)
    return () => {
      window.clearTimeout(timer)
      observer.disconnect()
    }
  }, [seen])

  const photo = useQuery({
    queryKey: keys.device(deviceId, "photo", chat),
    queryFn: ({ signal }) => loadPhoto(deviceId, chat, signal),
    enabled: seen && hasPhoto(chat),
    staleTime: PHOTO_LIFETIME,
    gcTime: PHOTO_LIFETIME,
  })

  return (
    <ContactAvatar
      ref={element}
      jid={chat}
      src={photo.data?.url || undefined}
      icon={isGroupJid(chat) ? UsersIcon : undefined}
      {...props}
    />
  )
}
