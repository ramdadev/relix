# Dashboard

Relix ships with a web dashboard. Open the server's address in a browser, for example `http://localhost:8080`.

The dashboard is a static React app that is compiled into the `relix` binary. It needs no Node.js process on the server, and it shares its origin with the API, so there is nothing to configure for CORS.

## Master password

The first time you open the dashboard, it asks you to choose a master password of at least 8 characters. If the server has an `api_key`, enter that once too, to show the server is yours. After that, the password is all you need to sign in.

You're asked for it again when you close the browser, after 12 hours without activity, and when the server restarts. Change it from the account menu in the top bar, which signs out every other browser.

**Setting the password also locks the API.** Without an `api_key`, the API is open to anyone who can reach the server until a password exists. From then on, every request needs a key: create one per number under **Device settings**, or set a global `api_key` for endpoints that aren't tied to one number, such as `GET /api/devices`, `/ws` and `/mcp`. See [Authentication](configuration.md#authentication).

Set the password right after installing, because whoever opens the dashboard first gets to choose it.

### Forgotten password

Run this in the directory with your `relix.yaml`, then open the dashboard right away to choose a new one:

```bash
./relix reset-password
```

The server can keep running. Without an `api_key`, the API is open again until the new password is set.

### Behind a reverse proxy

Use HTTPS if the server is reachable from the internet, so the password isn't sent in clear text. Pass the original `Host` header and set `X-Forwarded-Proto`; otherwise sign-in can be refused as a cross-origin request.

## What you can do

The top bar shows which number you are working with. Use it to switch numbers, change between light and dark, change the password, or sign out.

| Page | Features |
|------|----------|
| Overview | Connection state, message and webhook counters, shortcuts to common tasks, recent messages |
| Devices | Link a number by QR code or pairing code, label it, reconnect, remove |
| Inbox | Saved chats, updated live: reply, react, edit, delete, star, pin, forward, mark as read, download media, load older messages |
| Send message | Text, image, video, audio, document, sticker, location, contact, poll, mention, buttons |
| Broadcast | Send one text to many numbers |
| Scheduled & queue | Create, follow and cancel scheduled or queued messages |
| Status | Post a text or photo status |
| Groups | Create, join, leave, edit details, permissions, members, invite link |
| Channels | Follow, unfollow, mute |
| Contacts | Check numbers, look someone up, watch online status, block |
| Profile & privacy | Photo, About text, privacy settings |
| Device settings | Label, proxy, API keys, remove the number |
| AI auto-reply | Set up and test automatic answers, switch them on or off per number |
| API playground | Try every API endpoint, watch live events, copy cURL, JavaScript or Python code |

## Message history

Relix saves the messages of each linked number, so the inbox is still there after a restart. That includes messages sent from the phone, through the API and by the AI.

- **When you link a number**, the phone also sends its recent chats. How far back they go is up to WhatsApp. A number you linked with a version before 1.2.0 has to be removed and linked again to get them.
- **Load older messages**, at the top of a chat, shows older saved messages first and then asks the phone for more. The phone has to be online, and usually only continues from messages it sent when the number was linked. If it sends nothing, remove the number and link it again.
- **The clock button** in the inbox sets how long messages are kept: 30 days unless you change it, or forever. You can also turn saving off, which deletes everything saved. New messages then stay in memory for a day at most.
- **Photos, videos and files aren't saved**, only the information needed to download them from WhatsApp. After a while WhatsApp deletes them, and they open only on the phone.
- **Not saved:** status updates, channels, and the content of view-once messages. Disappearing messages disappear here too.
- **Deleting** a message or chat on the phone removes it here. Removing a number deletes its messages from Relix.

What people write is stored encrypted. See [Encryption](configuration.md#encryption) for what that covers and how to keep the key safe.

## API playground

**Developer → API playground** lists every endpoint from the server's own `/openapi.json`, so it always matches the version you run. Pick one, adjust the values, and send it.

- **Requests are real.** They run on this server and can send messages or change groups. Phone numbers in the example bodies are replaced with your own number, and `DELETE` requests ask for confirmation first.
- **Requests use your dashboard sign-in.** Enter an API key to test what that key is allowed to do. It is kept only until you leave the page.
- **Copied code** contains `YOUR_API_KEY`, never the key you entered.
- **`/ws`** opens a live view of the events your own app would receive.

## Good to know

- **Broadcasts need the page open.** Closing the tab ends the request and stops the remaining sends.
- **Forward and download** work for as long as Relix has the message.
- **Reverse proxies** must forward WebSocket upgrades on `/ws`, or live updates won't arrive.

## Building

Requires [Node.js](https://nodejs.org/) 22.22 or later. Build the dashboard before the Go binary, because `go build` embeds whatever is in `web/dist`:

```bash
cd web
npm ci
npm run build
cd ..
go build -o relix .
```

Without the first steps the binary still compiles and the API works, but `/` answers with a reminder to build the dashboard.

## Developing

Run Relix, then start Vite in a second terminal:

```bash
cd web
npm run dev
```

Vite proxies the API paths to `http://localhost:8080`. Set `RELIX_URL` to use another server:

```bash
RELIX_URL=http://192.168.1.10:8080 npm run dev
```

Check your changes with `npm run lint` and `npm run build`, which also type-checks.

Built with Vite, React, React Router, TanStack Query, Tailwind CSS and [shadcn/ui](https://ui.shadcn.com). Add components with `npx shadcn@latest add <name>`.
