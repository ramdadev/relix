import { useQuery } from "@tanstack/react-query"
import { SmartphoneIcon } from "lucide-react"

import { ContactAvatar } from "@/components/contact-avatar"
import { deviceName } from "@/lib/format"
import { avatarQuery } from "@/lib/queries"
import type { Device } from "@/lib/types"

const PHOTO_LIFETIME = 60 * 60_000

/** The WhatsApp photo of a linked number, or its initials while there is none. */
export function DeviceAvatar({
  device,
  ...props
}: Omit<React.ComponentProps<typeof ContactAvatar>, "jid" | "name" | "src"> & {
  device: Pick<Device, "id" | "label" | "phone" | "connected">
}) {
  const photo = useQuery({
    ...avatarQuery(device.id),
    enabled: Boolean(device.phone) && device.connected,
    staleTime: PHOTO_LIFETIME,
  })

  return (
    <ContactAvatar
      jid={device.id}
      name={deviceName(device)}
      src={photo.data?.url || undefined}
      icon={device.phone ? undefined : SmartphoneIcon}
      {...props}
    />
  )
}
