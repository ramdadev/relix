# Activity Diagrams

## 1. Linking a New Device (QR Scan)

```mermaid
flowchart TD
    A([Start]) --> B[POST /api/devices]
    B --> C[Server creates a new device\nand starts QR session]
    C --> D[Receive device_id UUID]
    D --> E[Open GET /api/devices/uuid/qr\nin browser]
    E --> F{QR available?}
    F -- Not ready 503 --> E
    F -- Available --> G[Display QR PNG]
    G --> H[Scan QR with\nWhatsApp on phone]
    H --> I{Success?}
    I -- Failed/Timeout --> J([Start over])
    I -- Success --> K[Device linked\nID changes to phone number]
    K --> L[GET /api/devices\nto see phone number]
    L --> M([Done])
```

---

## 2. Sending a Text Message

```mermaid
flowchart TD
    A([Start]) --> B[POST /api/devices/id/send\nwith phone and message]
    B --> C{Device found?}
    C -- No --> D[404 Not Found]
    C -- Yes --> E{Device connected?}
    E -- No --> F[Error: not connected]
    E -- Yes --> G[Send message via whatsmeow]
    G --> H{Success?}
    H -- Failed --> I[500 Internal Server Error]
    H -- Success --> J[200 OK\nstatus: sent]
    J --> K([Done])
```

---

## 3. Receiving an Incoming Message (Webhook + Retry)

```mermaid
flowchart TD
    A([Incoming message from WhatsApp]) --> B{Sent by myself?}
    B -- Yes --> C([Ignore])
    B -- No --> D{Recognized text\nor media?}
    D -- No --> C
    D -- Yes --> E{Webhook URL set?}
    E -- No --> C
    E -- Yes --> F[Build payload:\nmessage_id, from, media_type, etc.]
    F --> G[HTTP POST\nto the webhook URL]
    G --> H{Response?}
    H -- 2xx / 3xx / 4xx --> I([Done])
    H -- 5xx or error --> J{Retried 3 times?}
    J -- No --> K[Wait 1s / 2s / 4s]
    K --> G
    J -- Yes --> L[Log error\nstop]
    L --> I
```

---

## 4. Sending Media

```mermaid
flowchart TD
    A([Start]) --> B{Content-Type?}
    B -- application/json --> C[Read phone + url + caption]
    B -- multipart/form-data --> D[Read phone + caption + binary file]
    C --> E[Download file from URL]
    E --> F{Download OK?}
    F -- Failed --> G[500 Error]
    F -- Success --> H[Detect MIME type]
    D --> H
    H --> I{MIME type?}
    I -- image/* --> J[Upload as\nMediaImage]
    I -- audio/* --> K[Upload as\nMediaAudio]
    I -- video/* --> V[Upload as\nMediaVideo]
    I -- other --> L[Upload as\nMediaDocument]
    J --> M[Send ImageMessage]
    K --> N[Send AudioMessage]
    V --> W[Send VideoMessage]
    L --> O[Send DocumentMessage]
    M & N & W & O --> P[200 OK\nstatus: sent]
    P --> Q([Done])
```

---

## 5. Server Restart (Auto-Reconnect)

```mermaid
flowchart TD
    A([Server start]) --> B[Load all devices\nfrom SQLite]
    B --> C{Saved devices\nexist?}
    C -- No --> D[Server ready\nno active devices]
    C -- Yes --> E[Loop through each device]
    E --> F[Create whatsmeow client\nand connect]
    F --> G{Connect OK?}
    G -- Failed --> H[Log warning\nkeep trying in the background]
    G -- Success --> I[Device active\nWhatsApp sends what was missed]
    H --> E
    I --> E
    E --> J[All devices processed]
    J --> K[Server listening]
    K --> D
```
