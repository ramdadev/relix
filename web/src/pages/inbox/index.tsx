import { MessagesSquareIcon } from "lucide-react"
import { useParams } from "react-router"

import { EmptyState } from "@/components/query-state"
import { useDeviceId } from "@/lib/current-device"
import { cn } from "@/lib/utils"
import { ConversationList } from "@/pages/inbox/conversation-list"
import { Thread } from "@/pages/inbox/thread"

export default function InboxPage() {
  const deviceId = useDeviceId()
  const { chat } = useParams()

  return (
    <div className="flex h-full">
      <title>Inbox · Relix</title>
      <div
        className={cn(
          "h-full w-full shrink-0 border-r bg-card md:w-72 lg:w-80",
          chat && "hidden md:block"
        )}
      >
        <ConversationList deviceId={deviceId} activeChat={chat} />
      </div>
      <div className={cn("h-full min-w-0 flex-1", !chat && "hidden md:block")}>
        {chat ? (
          <Thread key={chat} deviceId={deviceId} chat={chat} />
        ) : (
          <EmptyState
            icon={MessagesSquareIcon}
            title="Pick a conversation"
            description="Relix doesn't store message history. You'll see what arrives while this tab is open."
          />
        )}
      </div>
    </div>
  )
}
