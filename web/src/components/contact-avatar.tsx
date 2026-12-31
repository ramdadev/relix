import { UserIcon } from "lucide-react"

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { toneFor } from "@/lib/tone"

/** A photo, or an icon in a color of its own while there is none. */
export function ContactAvatar({
  jid,
  src,
  alt = "",
  icon: Icon = UserIcon,
  className,
  ...props
}: Omit<React.ComponentProps<typeof Avatar>, "children"> & {
  jid: string
  src?: string
  alt?: string
  icon?: React.ComponentType<{ className?: string }>
}) {
  return (
    <Avatar className={className} {...props}>
      {src && <AvatarImage src={src} alt={alt} referrerPolicy="no-referrer" />}
      <AvatarFallback className={toneFor(jid)}>
        <Icon className="size-1/2" />
      </AvatarFallback>
    </Avatar>
  )
}
