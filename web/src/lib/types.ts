export type Device = {
  id: string
  label?: string
  phone?: string
  connected: boolean
  logged_in: boolean
  qr_pending: boolean
  webhook_url?: string
  /** The number has no URL of its own, so webhook_url is the one from Integrations. */
  webhook_default: boolean
  /** Missing until the number is linked. */
  linked_at?: string
}

export type AiSettings = {
  enabled: boolean
  provider: "" | "anthropic" | "openai"
  model: string
  base_url: string
  system_prompt: string
  max_tokens: number
  skip_groups: boolean
  max_history: number
  /** Seconds. */
  history_ttl: number
  /** Seconds before a reply; the actual wait is up to twice that. */
  reply_delay: number
  disabled_devices: string[]
}

export type AiState = AiSettings & {
  api_key_set: boolean
  /** Names only; the values stay on the server. */
  headers: string[]
  status: {
    replies: number
    last_reply_at?: string
    last_error?: string
    last_error_at?: string
  }
}

export type WebhookEvent =
  | "message"
  | "message_sent"
  | "receipt"
  | "message_edited"
  | "message_deleted"
  | "reaction"
  | "poll_vote"
  | "group"
  | "call"
  | "connection"
  | "presence"

export type Integrations = {
  webhook: {
    url: string
    secret_set: boolean
    events: WebhookEvent[]
    template: string
  }
  chatwoot: {
    url: string
    api_key_set: boolean
    account_id: number
    inbox_id: number
    skip_groups: boolean
    /** The AI stops in a chat once an agent answers. */
    pause_ai: boolean
    /** Where Chatwoot posts to; empty while it is off. */
    webhook_path: string
    /** Since the server started. */
    status: {
      copied: number
      replies: number
      last_webhook_at?: string
      last_error?: string
      last_error_at?: string
    }
  }
  n8n: { webhook_url: string; api_key_set: boolean }
}

/** Fields left out keep their value. Keys and the secret can be written, never read. */
export type IntegrationsChange = {
  webhook?: Partial<{
    url: string
    secret: string
    events: WebhookEvent[]
    template: string
  }>
  chatwoot?: Partial<{
    url: string
    api_key: string
    account_id: number
    inbox_id: number
    skip_groups: boolean
    pause_ai: boolean
  }>
  n8n?: Partial<{ webhook_url: string; api_key: string }>
}

export type AiChange = Partial<AiSettings & { api_key: string }>

/** Something the AI should know or do. */
export type AiSkill = {
  id: string
  name: string
  instructions: string
  /** Otherwise only in the chats that choose it. */
  all_chats: boolean
}

export type ChatAi = {
  reply: "default" | "always" | "never"
  instructions: string
  /** IDs, besides the skills for all chats. */
  skills: string[]
}

export type AiMessage = { role: "user" | "assistant"; content: string }

export type SendResult = { status: string; message_id?: string }

export type PhoneCheck = {
  phone: string
  is_on_whatsapp: boolean
  jid?: string
}

export type ContactInfo = { phone: string; picture_url?: string }

export type BroadcastSettings = {
  /** Seconds between messages, at random between these two. */
  min_delay: number
  max_delay: number
  /** Messages a day for all broadcasts of the number; 0 is no limit. */
  daily_limit: number
  /** Such as 08:00. Both empty is at any time. */
  send_from: string
  send_until: string
  time_zone: string
}

export type BroadcastPerson = {
  phone: string
  values?: Record<string, string>
}

export type RecipientStatus =
  "pending" | "sent" | "delivered" | "read" | "failed" | "skipped"

export type Broadcast = {
  id: string
  name: string
  message: string
  file_name?: string
  file_type?: string
  settings: BroadcastSettings
  status: "running" | "paused" | "finished" | "cancelled"
  /** Why Relix paused it by itself. */
  problem?: string
  /** Why a running one isn't sending right now. */
  waiting?: "offline" | "hours" | "daily_limit" | "queue" | "error"
  next_at?: string
  total: number
  counts: Record<RecipientStatus, number>
  created_at: string
  finished_at?: string
}

export type BroadcastResult = BroadcastPerson & {
  position: number
  status: RecipientStatus
  error?: string
  message_id?: string
  sent_at?: string
}

export type OutboxStatus =
  "pending" | "sending" | "sent" | "failed" | "cancelled"

export type ScheduledMessage = {
  id: string
  phone: string
  message: string
  scheduled_at: string
  created_at: string
  sent_at?: string
  status: OutboxStatus
  error?: string
}

export type RepeatRule = {
  repeat: "daily" | "weekly" | "monthly"
  /** For weekly, such as monday. */
  weekdays?: string[]
  /** For monthly. */
  day?: number
  time: string
  /** Empty means the server's. */
  time_zone: string
  end_date?: string
  max_sent?: number
}

export type NewRepeating = RepeatRule & { phone: string; message: string }

export type RepeatingRun = {
  due_at: string
  status: "sending" | "sent" | "failed" | "skipped"
  error?: string
  done_at?: string
}

export type Repeating = NewRepeating & {
  id: string
  status: "active" | "paused" | "finished"
  sent: number
  next: string[]
  last_run?: RepeatingRun
  created_at: string
}

export type QueuedMessage = {
  id: string
  phone: string
  message: string
  status: OutboxStatus
  retry_count: number
  max_retries: number
  created_at: string
  next_retry: string
  sent_at?: string
  error?: string
}

export type DeviceKey = {
  key: string
  device_id: string
  label: string
  created_at: string
}

export type GroupParticipant = {
  JID: string
  PhoneNumber: string
  IsAdmin: boolean
  IsSuperAdmin: boolean
  /** A hidden number, as far as WhatsApp shows it. */
  DisplayName: string
  Error: number
  Name: string
  Labels: Label[]
}

export type Group = {
  JID: string
  OwnerJID: string
  OwnerPN: string
  Name: string
  Topic: string
  IsLocked: boolean
  IsAnnounce: boolean
  GroupCreated: string
  Participants: GroupParticipant[] | null
  ParticipantCount: number
}

export type Newsletter = {
  id: string
  state: { type: string }
  thread_metadata: {
    invite: string
    name: { text: string }
    description: { text: string }
    subscribers_count: string
    verification: string
  }
  viewer_metadata: { mute: string; role: string } | null
}

export type PrivacyKey =
  | "last_seen"
  | "profile"
  | "status"
  | "online"
  | "read_receipts"
  | "group_add"
  | "call_add"
  | "messages"

export type PrivacySettings = Record<PrivacyKey, string>

export type MessageType =
  | "text"
  | "image"
  | "video"
  | "audio"
  | "document"
  | "sticker"
  | "location"
  | "contact"
  | "poll"

export type ChatMessage = {
  id: string
  chat: string
  sender: string
  sender_name?: string
  from_me: boolean
  type: MessageType
  text?: string
  media_mime?: string
  /** The preview of the first link, made by the sender's app. */
  link?: {
    url: string
    title?: string
    description?: string
    has_image: boolean
  }
  quoted?: string
  /** Names of the people tagged in text and quoted, by what stands after the @. */
  mentions?: Record<string, string>
  reactions?: { sender: string; emoji: string }[]
  edited?: boolean
  revoked?: boolean
  starred?: boolean
  pinned?: boolean
  /** How far a message from this number got; missing when that isn't known. */
  status?: "sent" | "delivered" | "read"
  time: string
}

export type LabelColor =
  "blue" | "teal" | "green" | "yellow" | "orange" | "pink" | "purple" | "gray"

export type Label = { id: string; name: string; color: LabelColor }

export type Chat = {
  chat: string
  /** The custom name, or else the one from WhatsApp. */
  name?: string
  custom_name: string
  labels: Label[]
  pinned: boolean
  archived: boolean
  /** On the phone; Relix can't change it. */
  muted: boolean
  unread: number
  last_message: ChatMessage
}

export type Contact = {
  jid: string
  phone: string
  /** The custom name, or else the one from WhatsApp. */
  name?: string
  custom_name: string
  labels: Label[]
  /** In the phone's address book. */
  saved: boolean
}

/** A status this number posted. */
export type StatusUpdate = {
  id: string
  type: ChatMessage["type"]
  /** The caption, for anything but text. */
  text?: string
  media_mime?: string
  background_color?: number
  time: string
  expires_at: string
}

export type MessagePage = { messages: ChatMessage[]; has_more: boolean }

export type MessageStats = {
  sent: number
  received: number
  /** Whether messages are saved, so that the counts survive a restart. */
  saved: boolean
}

export type HistorySettings = {
  save: boolean
  /** 0 keeps messages forever. */
  days: number
}

/** The events of /ws this dashboard uses. */
export type LiveEvent =
  | { event: "message" }
  | {
      event: "presence"
      device_id: string
      from: string
      available?: boolean
      time: string
    }
  /** A message is new, or something about it changed. */
  | { event: "chat"; device_id: string; message: ChatMessage; new?: boolean }
  /**
   * Chats changed as a whole. Without a number, that goes for all of them.
   * `read` names a chat of which only the unread count was reset, and
   * `changed` one that got another name or labels.
   */
  | { event: "chats"; device_id?: string; read?: string; changed?: string }
  /** The phone answered a request for older messages. */
  | {
      event: "history"
      device_id: string
      chats: string[]
      added: number
      /** What the phone says it has left; empty when it doesn't say. */
      status: "" | "more" | "end" | "no_access"
    }

export type HealthStatus = "ok" | "warning" | "error" | "off"

/** Something that Relix sends requests to. Counts start with the server. */
export type ServiceHealth = {
  status: HealthStatus
  done: number
  last_done_at?: string
  last_error?: string
  last_error_at?: string
}

export type NumberHealth = {
  id: string
  label?: string
  status: HealthStatus
  connection: "connected" | "disconnected" | "logged_out" | "banned"
  since?: string
  reason?: string
  /** How often the connection was lost since the server started. */
  drops: number
}

export type Updates = {
  current: string
  /** False for a build that isn't a release, which never checks. */
  supported: boolean
  enabled: boolean
  available: boolean
  latest?: string
  url?: string
  checked_at?: string
  /** Why Relix can't install the new version itself. */
  install_problem?: string
  /** Why the last update was undone. */
  install_failed?: string
}

export type Health = {
  status: HealthStatus
  version: string
  started_at: string
  /** Bytes, like the other sizes. */
  memory: number
  /** All of Relix, or only its data where the system does not tell. */
  memory_of: "process" | "data"
  database: {
    status: HealthStatus
    type: "sqlite" | "postgres"
    latency_ms: number
    size?: number
    disk_free?: number
    error?: string
  }
  numbers: NumberHealth[]
  outbox: {
    status: HealthStatus
    queued: number
    queue_failed: number
    scheduled_overdue: number
    scheduled_failed: number
    broadcasts: number
    broadcasts_paused: number
  }
  webhook: ServiceHealth
  chatwoot: ServiceHealth
  n8n: ServiceHealth
  ai: ServiceHealth
}

/** The stickers of a number, by ID. */
export type Stickers = {
  favorites: string[]
  recent: string[]
  /** More may follow in a moment. */
  loading: boolean
}

/** How far a message from this number got. Times are missing when they aren't known. */
export type MessageInfo = {
  id: string
  chat: string
  status?: "sent" | "delivered" | "read"
  time: string
  /** Everyone in the chat when it was sent, those who read it first. */
  receipts: PersonReceipt[]
}

export type PersonReceipt = {
  jid: string
  name?: string
  status: "sent" | "delivered" | "read"
  delivered_at?: string
  read_at?: string
}
