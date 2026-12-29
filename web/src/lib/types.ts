export type Device = {
  id: string
  label?: string
  phone?: string
  connected: boolean
  logged_in: boolean
  qr_pending: boolean
  webhook_url?: string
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
  disabled_devices: string[]
}

export type AiState = AiSettings & {
  api_key_set: boolean
  /** Names only; the values stay on the server. */
  headers: string[]
  source: "dashboard" | "config"
  has_config: boolean
  status: {
    replies: number
    last_reply_at?: string
    last_error?: string
    last_error_at?: string
  }
}

export type AiChange = Partial<AiSettings & { api_key: string }>

export type AiMessage = { role: "user" | "assistant"; content: string }

export type SendResult = { status: string; message_id?: string }

export type PhoneCheck = {
  phone: string
  is_on_whatsapp: boolean
  jid?: string
}

export type ContactInfo = { phone: string; picture_url?: string }

export type BlastResult = { phone: string; success: boolean; error?: string }

export type OutboxStatus = "pending" | "sent" | "failed" | "cancelled"

export type ScheduledMessage = {
  id: string
  phone: string
  message: string
  scheduled_at: string
  created_at: string
  sent_at?: string
  status: OutboxStatus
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
  DisplayName: string
  Error: number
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

export type LiveEvent = {
  event: "message" | "presence"
  message_id?: string
  device_id: string
  from: string
  chat?: string
  sender?: string
  push_name?: string
  message?: string
  media_type?: "image" | "audio" | "video" | "document"
  media_mime?: string
  caption?: string
  is_group?: boolean
  available?: boolean
  time: string
}
