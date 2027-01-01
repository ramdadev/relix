import { t, translateError } from "@/i18n"
import { setAuth } from "@/lib/auth"
import type { Method, OpenApiSpec } from "@/lib/openapi"
import type {
  AiChange,
  AiMessage,
  AiSkill,
  AiState,
  Broadcast,
  BroadcastPerson,
  BroadcastResult,
  BroadcastSettings,
  Chat,
  ChatAi,
  Contact,
  ContactInfo,
  Device,
  DeviceKey,
  Group,
  Health,
  HistorySettings,
  MessageStats,
  Label,
  MessageInfo,
  MessagePage,
  Newsletter,
  PhoneCheck,
  NewRepeating,
  PrivacySettings,
  Repeating,
  RepeatingRun,
  RepeatRule,
  QueuedMessage,
  RecipientStatus,
  ScheduledMessage,
  SendResult,
  Integrations,
  IntegrationsChange,
  Stickers,
  Updates,
  WebhookEvent,
  StatusUpdate,
} from "@/lib/types"

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = "ApiError"
    this.status = status
  }
}

const MAX_RATE_LIMIT_RETRIES = 4

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

async function send(
  method: Method,
  path: string,
  body?: unknown
): Promise<Response> {
  const headers: Record<string, string> = {}
  const isForm = body instanceof FormData
  if (body !== undefined && !isForm)
    headers["Content-Type"] = "application/json"

  for (let attempt = 0; ; attempt++) {
    let response: Response
    try {
      response = await fetch(path, {
        method,
        headers,
        body: isForm
          ? body
          : body === undefined
            ? undefined
            : JSON.stringify(body),
      })
    } catch {
      throw new ApiError(t("Can't reach the Relix server."), 0)
    }

    // The rate limiter rejects before the handler runs, so repeating never sends twice.
    // Retry-After marks too many password attempts instead, which need a real pause.
    if (
      response.status === 429 &&
      !response.headers.has("Retry-After") &&
      attempt < MAX_RATE_LIMIT_RETRIES
    ) {
      await wait(300 * 2 ** attempt)
      continue
    }

    if (!response.ok) {
      const message = await response
        .json()
        .then((data: { error?: string }) => data.error)
        .catch(() => undefined)
      throw new ApiError(
        message
          ? translateError(message)
          : t("Request failed ({status})", { status: response.status }),
        response.status
      )
    }
    return response
  }
}

async function request<T>(method: Method, path: string, body?: unknown) {
  try {
    const response = await send(method, path, body)
    if (response.status === 204) return undefined as T
    return (await response.json()) as T
  } catch (error) {
    if (error instanceof ApiError && error.status === 401)
      setAuth({ status: "signed-out" })
    throw error
  }
}

async function requestBlob(path: string) {
  return (await send("GET", path)).blob()
}

export type ApiResponse = {
  status: number
  statusText: string
  headers: [string, string][]
  type: string
  size: number
  ms: number
  text: string
  isJson: boolean
  /** Set for anything that isn't text. Whoever shows it must revoke it. */
  fileUrl?: string
}

/** Sends a request once and returns whatever comes back, errors included. */
export async function tryRequest({
  method,
  path,
  body,
  apiKey,
}: {
  method: Method
  path: string
  body?: unknown
  apiKey?: string
}): Promise<ApiResponse> {
  const headers: Record<string, string> = {}
  const isForm = body instanceof FormData
  if (body !== undefined && !isForm)
    headers["Content-Type"] = "application/json"
  if (apiKey) headers["X-API-Key"] = apiKey

  const start = performance.now()
  let response: Response
  let blob: Blob
  try {
    response = await fetch(path, {
      method,
      headers,
      body: isForm
        ? body
        : body === undefined
          ? undefined
          : JSON.stringify(body),
      // The session would hide what the key alone is allowed to do.
      credentials: apiKey ? "omit" : "same-origin",
      cache: "no-store",
    })
    blob = await response.blob()
  } catch {
    throw new ApiError(t("Can't reach the Relix server."), 0)
  }
  const ms = performance.now() - start
  if (response.status === 401 && !apiKey) setAuth({ status: "signed-out" })

  const type = (response.headers.get("Content-Type") ?? "").split(";")[0]
  const isText = type.startsWith("text/") || type === "application/json"
  let text = isText ? await blob.text() : ""
  let isJson = false
  if (type === "application/json") {
    try {
      text = JSON.stringify(JSON.parse(text), null, 2)
      isJson = true
    } catch {
      // Shown as it came.
    }
  }

  return {
    status: response.status,
    statusText: response.statusText,
    headers: [...response.headers],
    type,
    size: blob.size,
    ms,
    text,
    isJson,
    fileUrl: isText || !blob.size ? undefined : URL.createObjectURL(blob),
  }
}

export function formData(fields: Record<string, string | Blob | undefined>) {
  const form = new FormData()
  for (const [name, value] of Object.entries(fields)) {
    if (value !== undefined && value !== "") form.append(name, value)
  }
  return form
}

async function openSession(path: string, body: unknown) {
  try {
    await send("POST", path, body)
    setAuth({ status: "signed-in" })
  } catch (error) {
    // The password was set or reset elsewhere, so this form is out of date.
    if ((error as ApiError).status === 409) return auth.load()
    throw error
  }
}

export const auth = {
  /** Asks the server whether to show setup, sign-in or the dashboard. */
  load: async () => {
    setAuth({ status: "loading" })
    try {
      const response = await send("GET", "/api/auth")
      const state: {
        setup_required: boolean
        signed_in: boolean
      } = await response.json()
      if (state.setup_required) {
        setAuth({ status: "setup" })
      } else {
        setAuth({ status: state.signed_in ? "signed-in" : "signed-out" })
      }
    } catch (error) {
      setAuth({ status: "error", message: (error as ApiError).message })
    }
  },
  setup: async (password: string, api_key: string) => {
    await openSession("/api/auth/setup", { password, api_key })
  },
  login: async (password: string) => {
    await openSession("/api/auth/login", { password })
  },
  logout: async () => {
    await send("POST", "/api/auth/logout")
    setAuth({ status: "signed-out" })
  },
  changePassword: (current_password: string, new_password: string) =>
    request<unknown>("PUT", "/api/auth/password", {
      current_password,
      new_password,
    }),
}

export type MediaSource = { file?: File; url?: string }

export type StatusKind = "image" | "video" | "audio"

/** Who gets a status: everyone the phone shares with, only `people`, or everyone but them. */
export type StatusAudience = {
  mode: "all" | "only" | "except"
  people: string[]
}

const audienceBody = ({
  mode,
  people,
}: StatusAudience): { only?: string[]; except?: string[] } =>
  mode === "all" ? {} : { [mode]: people }

type MediaKind = "image" | "video" | "audio" | "document" | "sticker"

export const api = {
  devices: () => request<Device[]>("GET", "/api/devices"),
  addDevice: (options: { webhook_url: string; label: string }) =>
    request<{ device_id: string }>("POST", "/api/devices", options),
  pairDevice: (options: {
    phone: string
    webhook_url: string
    label: string
  }) =>
    request<{ device_id: string; code: string }>(
      "POST",
      "/api/devices/pair",
      options
    ),
  removeDevice: (id: string) =>
    request<void>("DELETE", `/api/devices/${encodeURIComponent(id)}`),
  openApi: () => request<OpenApiSpec>("GET", "/openapi.json"),
  health: () => request<Health>("GET", "/api/health"),
  updates: () => request<Updates>("GET", "/api/updates"),
  checkUpdates: () => request<Updates>("POST", "/api/updates/check"),
  setUpdates: (enabled: boolean) =>
    request<Updates>("PUT", "/api/updates", { enabled }),
  /** Answers once the new version is in place. Relix then restarts. */
  installUpdate: (version: string) =>
    request<unknown>("POST", "/api/updates/install", { version }),
  /** Waits until Relix is back. A restart ends the session, which tells it apart. */
  untilRestarted: async () => {
    const deadline = Date.now() + 60_000
    while (Date.now() < deadline) {
      await wait(1000)
      const state = await fetch("/api/auth")
        .then((response): Promise<{ signed_in: boolean }> => response.json())
        .catch(() => undefined)
      if (state?.signed_in === false) return
    }
    throw new ApiError(
      t("Relix isn't back after a minute. Look at the server."),
      0
    )
  },
  integrations: () => request<Integrations>("GET", "/api/integrations"),
  setIntegrations: (change: IntegrationsChange) =>
    request<Integrations>("PUT", "/api/integrations", change),
  previewWebhook: (template: string, event: WebhookEvent) =>
    request<{ body: string; fields: string[] }>(
      "POST",
      "/api/integrations/webhook/preview",
      { template, event }
    ),

  ai: () => request<AiState>("GET", "/api/ai"),
  setAi: (change: AiChange) => request<AiState>("PUT", "/api/ai", change),
  /** Asks the AI provider for real; `settings` don't have to be saved. */
  testAi: (settings: AiChange, messages: AiMessage[]) =>
    request<{ reply: string; ms: number }>("POST", "/api/ai/test", {
      settings,
      messages,
    }),
  aiSkills: () =>
    request<{ skills: AiSkill[] }>("GET", "/api/ai/skills").then(
      ({ skills }) => skills
    ),
  /** Without an ID, this creates a skill. */
  saveAiSkill: ({ id, ...skill }: Omit<AiSkill, "id"> & { id?: string }) =>
    id
      ? request<AiSkill>("PUT", `/api/ai/skills/${id}`, skill)
      : request<AiSkill>("POST", "/api/ai/skills", skill),
  deleteAiSkill: (id: string) =>
    request<unknown>("DELETE", `/api/ai/skills/${id}`),
  history: () => request<HistorySettings>("GET", "/api/history"),
  messageStats: (since: Date) =>
    request<MessageStats>(
      "GET",
      `/api/stats?since=${encodeURIComponent(since.toISOString())}`
    ),
  labels: () =>
    request<{ labels: Label[] }>("GET", "/api/labels").then(
      ({ labels }) => labels
    ),
  /** Without an ID, this creates a label. */
  saveLabel: ({ id, ...label }: Omit<Label, "id"> & { id?: string }) =>
    id
      ? request<Label>("PUT", `/api/labels/${id}`, label)
      : request<Label>("POST", "/api/labels", label),
  deleteLabel: (id: string) => request<unknown>("DELETE", `/api/labels/${id}`),
  linkPreviews: () =>
    request<{ enabled: boolean }>("GET", "/api/link-previews"),
  setLinkPreviews: (enabled: boolean) =>
    request<{ enabled: boolean }>("PUT", "/api/link-previews", { enabled }),
  setHistory: (settings: HistorySettings) =>
    request<HistorySettings>("PUT", "/api/history", settings),
  metrics: async () => (await send("GET", "/metrics")).text(),
  cancelScheduled: (id: string) =>
    request<unknown>("DELETE", `/api/scheduled/${encodeURIComponent(id)}`),
  cancelQueued: (id: string) =>
    request<unknown>("DELETE", `/api/queue/${encodeURIComponent(id)}`),
  revokeKey: (key: string) =>
    request<unknown>("DELETE", `/api/keys/${encodeURIComponent(key)}`),
}

export function deviceApi(
  deviceId: string,
  /** Makes everything sent with this a reply to that message. */
  replyTo?: { id: string; sender: string }
) {
  const base = `/api/devices/${encodeURIComponent(deviceId)}`
  const get = <T>(path: string) => request<T>("GET", base + path)
  const post = <T = SendResult>(path: string, body?: unknown) =>
    request<T>("POST", base + path, body)
  const sendNew = <T = SendResult>(path: string, body: object) => {
    const quote = { quoted_id: replyTo?.id, quoted_sender: replyTo?.sender }
    if (!(body instanceof FormData)) {
      return post<T>(path, replyTo ? { ...body, ...quote } : body)
    }
    for (const [name, value] of Object.entries(quote)) {
      if (value) body.append(name, value)
    }
    return post<T>(path, body)
  }
  const put = <T = { updated: boolean }>(path: string, body: unknown) =>
    request<T>("PUT", base + path, body)
  const query = (params: Record<string, string>) =>
    `?${new URLSearchParams(params)}`

  return {
    status: () => get<Device>("/status"),
    qr: () => requestBlob(`${base}/qr`),
    reconnect: () => post("/reconnect"),
    setLabel: (label: string) => put("/label", { label }),
    setWebhook: (url: string) => put("/webhook", { webhook_url: url }),

    chats: () => get<{ chats: Chat[] }>("/chats").then(({ chats }) => chats),
    contacts: () =>
      get<{ contacts: Contact[] }>("/contacts").then(
        ({ contacts }) => contacts
      ),
    updateChat: (
      chat: string,
      change: {
        name?: string
        labels?: string[]
        pinned?: boolean
        archived?: boolean
      }
    ) =>
      request<unknown>(
        "PUT",
        `${base}/chats/${encodeURIComponent(chat)}`,
        change
      ),
    deleteChat: (chat: string) =>
      request<unknown>("DELETE", `${base}/chats/${encodeURIComponent(chat)}`),
    chatAi: (chat: string) =>
      get<ChatAi>(`/chats/${encodeURIComponent(chat)}/ai`),
    setChatAi: (chat: string, change: ChatAi) =>
      put<ChatAi>(`/chats/${encodeURIComponent(chat)}/ai`, change),
    messages: (chat: string, before?: string) =>
      get<MessagePage>(
        `/chats/${encodeURIComponent(chat)}/messages${before ? query({ before }) : ""}`
      ),
    readChat: (chat: string) =>
      post<unknown>(`/chats/${encodeURIComponent(chat)}/read`),
    requestHistory: (chat: string) =>
      post<unknown>(`/chats/${encodeURIComponent(chat)}/history`),

    sendText: (body: { phone: string; message: string }) =>
      sendNew("/send", body),
    sendMedia: (
      kind: MediaKind,
      phone: string,
      source: MediaSource,
      extra: { caption?: string; filename?: string; ptt?: boolean } = {}
    ) =>
      sendNew(
        `/send/${kind}`,
        source.file
          ? formData({
              phone,
              file: source.file,
              caption: extra.caption,
              filename: extra.filename,
              ptt: extra.ptt ? "true" : undefined,
            })
          : { phone, url: source.url, ...extra }
      ),
    stickers: () => get<Stickers>("/stickers"),
    stickerUrl: (id: string) => `${base}/stickers/${id}`,
    sendSticker: (phone: string, id: string) =>
      sendNew("/send/sticker", { phone, sticker_id: id }),
    sendLocation: (body: {
      phone: string
      latitude: number
      longitude: number
      name: string
      address: string
    }) => sendNew("/send/location", body),
    sendContact: (body: {
      phone: string
      contact_name: string
      contact_phone: string
    }) => sendNew("/send/contact", body),
    sendPoll: (body: {
      phone: string
      question: string
      options: string[]
      selectable_count: number
    }) => sendNew("/send/poll", body),
    sendMention: (body: {
      group_jid: string
      message: string
      mentions: string[]
    }) => sendNew<{ sent: boolean }>("/send/mention", body),
    sendButtons: (body: {
      phone: string
      body: string
      footer: string
      buttons: { id: string; text: string }[]
    }) => post<{ sent: boolean }>("/send/buttons", body),
    forward: (message_id: string, to: string) =>
      post<{ forwarded: boolean }>("/send/forward", { message_id, to }),
    broadcasts: () =>
      get<{ broadcasts: Broadcast[] }>("/broadcasts").then(
        (data) => data.broadcasts
      ),
    broadcast: (id: string) => get<Broadcast>(`/broadcasts/${id}`),
    broadcastResults: (
      id: string,
      status: RecipientStatus | "all",
      limit: number,
      offset: number
    ) =>
      get<{ recipients: BroadcastResult[] }>(
        `/broadcasts/${id}/recipients${query({
          ...(status !== "all" && { status }),
          limit: String(limit),
          offset: String(offset),
        })}`
      ).then((data) => data.recipients),
    startBroadcast: (
      body: BroadcastSettings & {
        name: string
        message: string
        recipients: BroadcastPerson[]
      },
      file?: File
    ) => {
      if (!file) return post<Broadcast>("/broadcasts", body)
      const form = new FormData()
      form.set("data", JSON.stringify(body))
      form.set("file", file)
      return post<Broadcast>("/broadcasts", form)
    },
    changeBroadcast: (id: string, action: "pause" | "resume" | "cancel") =>
      post<Broadcast>(`/broadcasts/${id}/${action}`),
    deleteBroadcast: (id: string) =>
      request<{ deleted: boolean }>("DELETE", `${base}/broadcasts/${id}`),
    /** Where the browser downloads the report. */
    broadcastReportUrl: (id: string) => `${base}/broadcasts/${id}/report`,
    sendTextStatus: (
      text: string,
      background_color: number,
      audience: StatusAudience
    ) =>
      post<{ sent: boolean }>("/send/status/text", {
        text,
        background_color,
        ...audienceBody(audience),
      }),
    sendFileStatus: (
      kind: StatusKind,
      source: MediaSource,
      extra: { caption?: string; background_color?: number },
      audience: StatusAudience
    ) => {
      const people = audienceBody(audience)
      return post<{ sent: boolean }>(
        `/send/status/${kind}`,
        source.file
          ? formData({
              file: source.file,
              caption: extra.caption,
              background_color: extra.background_color?.toString(),
              only: people.only?.join(","),
              except: people.except?.join(","),
            })
          : { url: source.url, ...extra, ...people }
      )
    },
    statusAudience: () =>
      get<{
        setting: "contacts" | "blacklist" | "whitelist"
        recipients: number
      }>("/statuses/audience"),
    statuses: () =>
      get<{ statuses: StatusUpdate[] }>("/statuses").then(
        ({ statuses }) => statuses
      ),
    deleteStatus: (status: string) =>
      request<unknown>(
        "DELETE",
        `${base}/statuses/${encodeURIComponent(status)}`
      ),

    markRead: (phone: string, message_id: string, sender: string) =>
      post("/message/read", { phone, message_id, sender }),
    react: (phone: string, message_id: string, sender: string, emoji: string) =>
      post("/message/react", { phone, message_id, sender, emoji }),
    edit: (phone: string, message_id: string, new_text: string) =>
      post("/message/edit", { phone, message_id, new_text }),
    revoke: (phone: string, message_id: string) =>
      post("/message/revoke", { phone, message_id }),
    star: (phone: string, message_id: string, starred: boolean) =>
      post("/message/star", { phone, message_id, starred }),
    pin: (
      phone: string,
      message_id: string,
      pinned: boolean,
      duration = 86400
    ) => post("/message/pin", { phone, message_id, pinned, duration }),
    messageInfo: (messageId: string) =>
      get<MessageInfo>(`/message/${encodeURIComponent(messageId)}/info`),
    linkImageUrl: (messageId: string) =>
      `${base}/message/${encodeURIComponent(messageId)}/link-image`,
    downloadMedia: (messageId: string) =>
      requestBlob(`${base}/message/${encodeURIComponent(messageId)}/download`),

    checkPhones: (phones: string[]) =>
      post<PhoneCheck[]>("/user/check", { phones }),
    contactInfo: (phone: string) =>
      post<ContactInfo[]>("/user/info", { phone }),
    setBlocked: (phone: string, blocked: boolean) =>
      post("/user/block", { phone, action: blocked ? "block" : "unblock" }),
    subscribePresence: (phone: string) =>
      post("/user/presence/subscribe", { phone }),
    avatar: (phone = "") =>
      get<{ url: string }>(`/user/avatar${phone ? query({ phone }) : ""}`),
    /** The small photo of a person or group. */
    photo: (phone: string) =>
      get<{ url: string }>(`/user/avatar${query({ phone, preview: "true" })}`),
    setAvatar: (file: Blob) => put("/user/avatar", formData({ file })),
    setAbout: (text: string) => put("/user/about", { text }),
    blocklist: () => get<{ blocked: string[] }>("/user/blocklist"),
    privacy: () => get<PrivacySettings>("/user/privacy"),
    setPrivacy: (settings: Partial<PrivacySettings>) =>
      put<PrivacySettings>("/user/privacy", settings),

    groups: async () =>
      (await get<{ groups: Group[] | null }>("/group/list")).groups ?? [],
    group: (jid: string) => get<Group>(`/group${query({ jid })}`),
    createGroup: (name: string, participants: string[]) =>
      post<Group>("/group", { name, participants }),
    updateParticipants: (
      jid: string,
      action: "add" | "remove" | "promote" | "demote",
      participants: string[]
    ) => post("/group/participants", { jid, action, participants }),
    joinGroup: (link: string) => post<{ jid: string }>("/group/join", { link }),
    leaveGroup: (jid: string) => post("/group/leave", { jid }),
    setGroupName: (group_jid: string, name: string) =>
      put("/group/name", { group_jid, name }),
    setGroupDescription: (group_jid: string, description: string) =>
      put("/group/description", { group_jid, description }),
    setGroupIcon: (group_jid: string, file: Blob) =>
      put(`/group/icon${query({ group_jid })}`, formData({ file })),
    setGroupSettings: (
      group_jid: string,
      settings: { announce?: boolean; locked?: boolean }
    ) => put("/group/settings", { group_jid, ...settings }),
    inviteLink: (group_jid: string, reset = false) =>
      get<{ link: string }>(
        `/group/invite-link${query({ group_jid, ...(reset && { reset: "true" }) })}`
      ),

    newsletters: async () =>
      (await get<Newsletter[] | null>("/newsletter")) ?? [],
    newsletter: (jid: string) =>
      get<Newsletter>(`/newsletter/${encodeURIComponent(jid)}`),
    followNewsletter: (jid: string, follow: boolean) =>
      post<unknown>("/newsletter/follow", { jid, follow }),
    muteNewsletter: (jid: string, muted: boolean) =>
      post<unknown>("/newsletter/mute", { jid, muted }),

    scheduled: async () =>
      (await get<{ scheduled: ScheduledMessage[] }>("/scheduled")).scheduled,
    schedule: (body: {
      phone: string
      message: string
      scheduled_at: string
    }) => post<ScheduledMessage>("/scheduled", body),
    repeating: async () =>
      (await get<{ repeating: Repeating[] }>("/repeating")).repeating,
    createRepeating: (body: NewRepeating) =>
      post<Repeating>("/repeating", body),
    updateRepeating: (id: string, body: NewRepeating) =>
      put<Repeating>(`/repeating/${id}`, body),
    changeRepeating: (id: string, action: "pause" | "resume" | "skip") =>
      post<Repeating>(`/repeating/${id}/${action}`),
    deleteRepeating: (id: string) =>
      request<unknown>("DELETE", `${base}/repeating/${id}`),
    previewRepeating: async (rule: RepeatRule) =>
      (await post<{ next: string[] }>("/repeating/preview", rule)).next,
    repeatingRuns: async (id: string) =>
      (await get<{ runs: RepeatingRun[] }>(`/repeating/${id}/runs`)).runs,
    queued: async () =>
      (await get<{ queued: QueuedMessage[] }>("/queue")).queued,
    enqueue: (body: { phone: string; message: string }) =>
      post<QueuedMessage>("/queue", body),

    proxy: () => get<{ proxy_url: string }>("/proxy"),
    setProxy: (proxy_url: string) =>
      put<{ proxy_url: string }>("/proxy", { proxy_url }),
    keys: async () => (await get<{ keys: DeviceKey[] }>("/keys")).keys,
    createKey: (label: string) => post<DeviceKey>("/keys", { label }),
  }
}
