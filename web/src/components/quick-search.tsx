import { SearchIcon } from "lucide-react"
import { useEffect, useState } from "react"
import { useNavigate } from "react-router"

import { ContactAvatar } from "@/components/contact-avatar"
import { Button } from "@/components/ui/button"
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Kbd } from "@/components/ui/kbd"
import { t } from "@/i18n"
import { useChats } from "@/lib/chats"
import { devicePath } from "@/lib/current-device"
import { deviceName, formatPhone } from "@/lib/format"
import {
  NUMBER_GROUPS,
  SERVER_PAGES,
  TOOL_GROUPS,
  useCurrentPlace,
} from "@/lib/navigation"
import { useChatName } from "@/lib/use-chat-name"

const SHORTCUT = /Mac|iPhone|iPad/.test(navigator.userAgent) ? "⌘ K" : "Ctrl K"

/** How many chats to suggest before the user types. */
const RECENT_CHATS = 5

/** Jumps to a page, a chat or a number. Opens with Ctrl K or ⌘ K. */
export function QuickSearch() {
  const [open, setOpen] = useState(false)
  // Counts the searches, so each one starts empty, also while the last one closes.
  const [search, setSearch] = useState(0)

  const start = () => {
    setSearch((count) => count + 1)
    setOpen(true)
  }

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key.toLowerCase() !== "k") return
      if (!(event.ctrlKey || event.metaKey) || event.shiftKey || event.altKey)
        return
      event.preventDefault()
      setSearch((count) => count + 1)
      setOpen((current) => !current)
    }
    window.addEventListener("keydown", onKeyDown)
    return () => window.removeEventListener("keydown", onKeyDown)
  }, [])

  return (
    <>
      <Button
        variant="outline"
        className="hidden w-72 shrink justify-start bg-background font-normal text-muted-foreground xl:flex"
        onClick={start}
      >
        <SearchIcon data-icon="inline-start" />
        <span className="truncate">{t("Search pages and chats")}</span>
        <Kbd className="ml-auto">{SHORTCUT}</Kbd>
      </Button>
      <Button
        variant="ghost"
        size="icon"
        className="xl:hidden"
        aria-label={t("Search pages and chats")}
        onClick={start}
      >
        <SearchIcon />
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="top-[15%] translate-y-0 overflow-hidden p-0 sm:max-w-lg"
          showCloseButton={false}
        >
          <DialogHeader className="sr-only">
            <DialogTitle>{t("Search pages and chats")}</DialogTitle>
            <DialogDescription>
              {t("Type a page, a chat or a number.")}
            </DialogDescription>
          </DialogHeader>
          <Results key={search} onDone={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  )
}

function Results({ onDone }: { onDone: () => void }) {
  const navigate = useNavigate()
  const { linked, deviceId } = useCurrentPlace()
  const { data: chats = [] } = useChats(deviceId)
  const chatName = useChatName(deviceId ?? "")
  const [term, setTerm] = useState("")

  const open = (path: string) => {
    navigate(path)
    onDone()
  }

  const groups = [
    { label: t("Server"), pages: SERVER_PAGES },
    ...(deviceId
      ? NUMBER_GROUPS.map(({ label, pages }) => ({
          label,
          pages: pages.map((item) => ({
            ...item,
            path: devicePath(deviceId, item.page),
          })),
        }))
      : []),
    ...TOOL_GROUPS,
  ]
  const shownChats = term.trim() ? chats : chats.slice(0, RECENT_CHATS)

  return (
    <Command loop>
      <CommandInput
        autoFocus
        value={term}
        onValueChange={setTerm}
        placeholder={t("Type a page, a chat or a number.")}
      />
      <CommandList className="mt-1 max-h-96">
        <CommandEmpty>{t("No matches")}</CommandEmpty>
        {deviceId && shownChats.length > 0 && (
          <CommandGroup heading={t("Chats")}>
            {shownChats.map(({ chat }) => (
              <CommandItem
                key={chat}
                value={`${chatName(chat)} ${chat}`}
                onSelect={() =>
                  open(
                    devicePath(deviceId, `inbox/${encodeURIComponent(chat)}`)
                  )
                }
              >
                <ContactAvatar
                  jid={chat}
                  name={chatName(chat)}
                  className="size-6 text-xs"
                />
                <span className="truncate">{chatName(chat)}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        )}
        {groups.map((group) => (
          <CommandGroup key={group.label} heading={group.label}>
            {group.pages.map(({ path, label, icon: Icon }) => (
              <CommandItem
                key={path}
                // The path also matches the English name of a page.
                value={`${label} ${path}`}
                onSelect={() => open(path)}
              >
                <Icon className="text-muted-foreground" />
                {label}
              </CommandItem>
            ))}
          </CommandGroup>
        ))}
        {linked.length > 1 && (
          <CommandGroup heading={t("Switch number")}>
            {linked.map((device) => (
              <CommandItem
                key={device.id}
                value={`${deviceName(device)} ${device.id}`}
                onSelect={() => open(devicePath(device.id))}
              >
                <ContactAvatar
                  jid={device.id}
                  name={deviceName(device)}
                  className="size-6 text-xs"
                />
                <span className="truncate">{deviceName(device)}</span>
                {device.label && (
                  <span className="truncate text-xs text-muted-foreground">
                    {formatPhone(device.id)}
                  </span>
                )}
              </CommandItem>
            ))}
          </CommandGroup>
        )}
      </CommandList>
    </Command>
  )
}
