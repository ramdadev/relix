import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"
import { toneFor } from "@/lib/tone"
import { cn } from "@/lib/utils"

/** Initials for a name, or the last two digits for a bare phone number. */
function initials(name: string) {
  const text = name.replace(/[^\p{L}\p{N} ]/gu, "")
  if (!/\p{L}/u.test(text)) return text.replaceAll(" ", "").slice(-2) || "?"
  return text
    .split(" ")
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0].toUpperCase())
    .join("")
}

export function ContactAvatar({
  jid,
  name,
  src,
  alt = "",
  icon: Icon,
  className,
  ...props
}: Omit<React.ComponentProps<typeof Avatar>, "children"> & {
  jid: string
  name: string
  src?: string
  alt?: string
  icon?: React.ComponentType<{ className?: string }>
}) {
  return (
    <Avatar className={className} {...props}>
      {src && <AvatarImage src={src} alt={alt} referrerPolicy="no-referrer" />}
      <AvatarFallback className={cn("font-medium", toneFor(jid))}>
        {Icon ? <Icon className="size-4" /> : initials(name)}
      </AvatarFallback>
    </Avatar>
  )
}
