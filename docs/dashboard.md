# Dashboard

Relix ships with a web dashboard. Open the server's address in a browser, for example `http://localhost:8080`.

The dashboard is a static React app that is compiled into the `relix` binary. It needs no Node.js process on the server, and it shares its origin with the API, so there is nothing to configure for CORS.

## Master password

The first time you open the dashboard, it asks for the API key, to show the server is yours, and for a master password of at least 8 characters. The key is `api_key` in `relix.yaml`, or else in the file `relix-api.key` next to the database. After that, the password is all you need to sign in.

You're asked for it again when you close the browser, after 12 hours without activity, and when the server restarts. Change it from the account menu in the top bar, which signs out every other browser.

Apps can't use the password. They need an API key: the global one, or one per number that you create under **Device settings**. See [Authentication](configuration.md#authentication).

### Forgotten password

Run this in the directory with your `relix.yaml`, then open the dashboard to choose a new one:

```bash
./relix reset-password
```

The server can keep running. You need the API key again to set the new password.

### Behind a reverse proxy

Use HTTPS if the server is reachable from the internet, so the password isn't sent in clear text. Pass the original `Host` header and set `X-Forwarded-Proto`; otherwise sign-in can be refused as a cross-origin request.

## What you can do

The top bar shows the page you are on and the number you are working with, which you can switch there. Search with **Ctrl K** (**⌘ K** on a Mac) to jump to a page, a chat or a number. The account menu on the right changes the language, the theme, the sound for new messages and the password, and signs you out.

| Page | Features |
|------|----------|
| Overview | Connection state, messages sent and received today, webhooks delivered since the server started, shortcuts to common tasks, recent messages |
| Devices | Link a number by QR code or pairing code, label it, change its webhook URL, see when it was added, reconnect, remove |
| Server health | Whether the database, numbers, webhook, Chatwoot, n8n and AI work, what waits to be sent, and whether there is a new version |
| Inbox | Saved chats, updated live: [write, send files and everything else](#writing-in-the-inbox), reply, react, edit, delete, star, pin, forward, mark as read, view photos large, download media, load older messages, name and label chats, pin, archive and delete chats, set the AI per chat |
| Send message | Text, image, video, audio, document, sticker, location, contact, poll, mention, buttons (experimental) |
| Broadcast | Send a personal message to many people from a list or CSV file, pause or cancel it, see who got and read it |
| Scheduled & queue | Schedule a message for later, [repeat one](#repeating-messages), or queue one until the number is online |
| Status | Post a text, photo, video or voice status, choose who sees it, see the ones you posted, delete them |
| Groups | Create, join, leave, edit details, permissions, members, invite link |
| Channels | Follow, unfollow, mute |
| Contacts | See, search, add and label contacts, check numbers, look someone up, watch online status, block |
| Profile & privacy | Photo, About text, privacy settings |
| Device settings | Label, webhook URL, proxy, API keys, remove the number |
| AI auto-reply | Set up and test automatic answers, teach the AI [skills](integrations.md#skills-and-instructions-per-chat), switch them on or off per number |
| Integrations | Send messages to a [webhook](webhooks.md) or [n8n](integrations.md#n8n), and answer them from [Chatwoot](integrations.md#chatwoot) |
| API playground | Try every API endpoint, watch live events, copy cURL, JavaScript or Python code |

## Language

The dashboard is available in English and Indonesian. It starts in the language of your browser, or in English if that one isn't available. Change it in the account menu or on the sign-in page; it applies to this browser only. The page reloads when you switch, so send or save what you are typing first.

Some texts stay in English: the endpoint descriptions in the API playground, which come from the API itself, and less common error messages from the server.

Want to add another? See [Adding a language](#adding-a-language).

## Sound

The dashboard plays a short sound when a message comes in, for all your numbers and on every page.

- **It stays quiet** for the chat you are reading, for what you send yourself, and for chats that are archived or muted on WhatsApp. Several messages at once make one sound.
- **Sound for new messages** in the account menu turns it off or on, for this browser only.
- **The dashboard has to be open** in a tab, which may be in the background. Browsers allow sound only after you clicked or typed something on the page.

## Links

Web addresses in messages can be clicked and open in a new tab. When the sender's app sent a preview along, the title, description and picture show above the text.

- **Relix doesn't open links that others send**, so nobody sees the address of your server that way.
- **The preview is made by the sender** and can say something else than the page does. Look at the address under it before you click.

Links **you send** from Relix get a preview too, for the first address with `https://`, `http://` or `www.` in a text message. This covers the inbox, the API, broadcasts, scheduled messages and Chatwoot. For AI replies, the exact link has to be in your instructions or skills.

- **Relix opens the page to make it**, so that site sees the address of your server. Addresses in your own network are refused.
- **The message waits up to 5 seconds.** Some sites don't let servers in, or have no title; the message then goes out without a preview.
- **Links that work only once**, such as sign-in links, can be used up by this.
- **Turn it off** under Automation → Integrations → Link previews.

## Writing in the inbox

- **Files:** drag them onto the open chat, paste them, or use the **+** button. They wait above the text until you press Send, up to 30 at a time and 50 MB each. Your text becomes the caption of the first file that can have one.
- **How files arrive:** JPEG and PNG as photos, MP4 as video, and MP3, M4A, AAC and OGG as audio. WebP, AVIF and BMP pictures are turned into JPEG. Everything else goes as a document. To send a photo in its original quality, choose **+ → Documents**.
- **The + button** also has stickers, locations, contacts and polls, and mentions in groups. The microphone records a voice message.
- **Emoji:** the smiley opens all of them. Search in English or Indonesian; Relix remembers the ones you use and your skin tone. The skin tones show where there are emoji that have them.
- **Stickers:** the sticker button shows the favorites of your phone and the ones you used last. A click sends one right away.
  - **Favorites** follow the phone when you add or remove one there. To get a sticker in here, make it a favorite on the phone.
  - **Recently used** has up to 60 stickers sent from Relix, the phone or another linked device. What you used before linking the number only comes along when you link it.
  - Some of WhatsApp's own animated stickers can't be shown in a browser and are left out, as are old ones that WhatsApp no longer has.
- **Several in a row:** the box is empty as soon as you send, so you can go on writing. Messages go out in order. If one fails, it and the ones after it come back into the box.
- **Drafts:** text, files and the message you reply to stay with a chat when you open another one, and the list shows **Draft**. Text also survives a reload of the page, files don't. Closing the tab or signing out clears all drafts.
- If a file fails, the ones after it stay in the box. Press Send to try again; what was already sent isn't sent twice.

## Profile photos

The inbox shows the WhatsApp photo of people and groups. Someone without a photo, or who hides it from your number, gets an icon instead. Relix only asks WhatsApp for the chats you can see, one at a time, so photos can appear a moment later. A changed photo can take up to an hour to show.

## Ticks

Your own messages show how far they got, like on WhatsApp:

- **One tick:** WhatsApp has the message.
- **Two grey ticks:** it reached the phone of the other person.
- **Two blue ticks:** the other person read it.

In the chat with your own number, messages have blue ticks right away. Blue ticks need **Read receipts** to be on for both of you. You find yours under Profile & privacy. In groups, two grey ticks mean that **everyone** received it, and blue ticks that everyone read it, as on WhatsApp. So one member whose phone is off keeps it at one tick. Relix follows a group message for 30 days; those sent with v1.6.4 or older stay at one tick. Messages that v1.5.1 or older saved have no ticks.

**… → Message info** on a message you sent shows when it was sent, delivered and read. In a group it lists who read it, who only received it and who didn't get it yet, each with the time. Relix keeps these times for 30 days, for messages sent with v1.6.8 or newer. Someone who turned off read receipts stays under **Delivered to**, except in groups, where WhatsApp always sends them.

## Pinned and archived chats

Pinned chats stay at the top of the inbox, and archived ones move to **Archived** above the list. Both are the same as on WhatsApp: a chat you pin or archive on the phone changes in Relix too, and the other way round.

- **The ⋮ menu** of a chat pins or archives it, in the list and in the open chat. The number has to be connected.
- **Archiving a chat** unpins it. It stays archived when a new message comes, and its unread messages don't count in the menu.
- **Searching** also finds archived chats.
- **WhatsApp allows 3 pinned chats**, or 20 with WhatsApp Plus. With Plus, pin the fourth on the phone; after that Relix lets you pin more.

A pinned or archived chat shows up once Relix has a message of it. If you turned off **Keep chats archived** on the phone, a chat that comes back there after a new message can still be in the archive in Relix.

## Deleting a chat

**Delete chat** in the ⋮ menu of a chat removes the whole conversation from Relix and from your own WhatsApp, after you confirm it. The number has to be connected.

- **The other person keeps their messages.** To take back a single message for everyone, delete that message instead.
- **You stay in a group** whose chat you delete.
- **The name and labels stay,** and the chat comes back when a new message arrives.
- **It can't be undone.** A chat you delete on the phone disappears from Relix too.

## Chat names and labels

Give a chat your own name, or sort chats with coloured labels such as "New order" or "Paid". Only Relix shows them; nothing changes on WhatsApp.

- **The tag button in an open chat** sets its name and labels. Leave the name empty to go back to the one from WhatsApp.
- **The name is used everywhere:** in the inbox, in groups and their list of members, and for tagged people. Without one, Relix uses the name from the phone's address book, else the one the person chose.
- **The tags button above the list** creates, changes and deletes labels. All numbers share the same labels.
- **The labels under the search box** show only the chats that have them.

Removing a number deletes the names you gave its chats and takes their labels off. The labels themselves stay.

## Status

The Status page posts a text, photo, video or voice recording, from your computer or from a link, that your contacts can see for 24 hours. Above it are the statuses this number posted that are still visible, also from the phone, with the time they have left.

- **Who can see it:** everyone the phone shares statuses with, only the contacts you pick, or everyone except them. This can't reach more people than the setting on the phone, and doesn't change it. If the phone shares with selected people only, change that on the phone first.
- **Videos** have to be MP4 files. Keep them short, because WhatsApp limits the length of a status.
- **Voice:** record it with your microphone (up to 5 minutes) and listen to it before you post, or upload any audio file the browser can play, which it converts. Both need HTTPS, or Relix on your own computer; otherwise upload an OGG file with Opus audio.
- **Deleting** one takes it back on WhatsApp too.
- Statuses posted before version 1.3.0 don't show up, and neither do those of other people.
- They are stored [encrypted](configuration.md#encryption) and disappear after 24 hours.

## Repeating messages

**Scheduled & queue → Repeating** sends the same text to one person or group every day, on the weekdays you pick, or on a day of the month. Shorter months use their last day. It ends never, on a date, or after a number of sent messages, and the form shows the next 3 times before you save.

- **Time zone:** times are in the time zone of the browser you created it with, wherever the server is.
- **Offline:** if the number or the server is offline at that time, the message goes out once it is back, up to an hour late. After that this time is skipped. Relix never catches up on several at once.
- **The menu of a row** edits, pauses or resumes it, skips the next time, and shows what happened the last 100 times.
- The text is stored [encrypted](configuration.md#encryption). Removing the number deletes its repeating messages.

A message scheduled for one time also waits for the number to come back, up to 24 hours. If Relix stops at the very moment it sends something, it reports that as failed instead of risking to send it twice.

## Server health

The page checks every 10 seconds how Relix is doing.

- **Numbers:** connected or not, since when, and how often the connection was lost since the server started.
- **Database:** how fast it answers and how big it is. With SQLite it also warns when less than 1 GB of disk space is left.
- **Outgoing messages:** what waits in the queue, scheduled and repeating messages that are late, failed or were missed, and broadcasts that Relix paused because of a problem.
- **Webhook, Chatwoot, n8n and AI:** the last error, until a request works again. A webhook that answers with an error such as 404 shows here too.

To be warned when the server is down, point an uptime monitor at [`/health`](api.md#health-check).

## New versions

Once a day, Relix asks GitHub for the number of the latest release. When there is a newer one, the menu marks **Server health** and that page links to the release notes.

**Check for updates** at the bottom of that page asks right away, also when the daily check is off.

**Update now** on that page installs it. Relix downloads the release from GitHub, compares its checksum, tries whether it runs on your server, and restarts with the same options. That takes a few seconds, your numbers stay linked, and you sign in again afterwards.

- Relix never updates without you clicking the button.
- The version before stays next to the program, with `.old` added to its name. If the new one can't start, Relix goes back to it by itself and shows why. To go back later, stop Relix and rename that file to `relix`.
- The database isn't copied. Make a backup first if you want to be sure.
- The button is missing, with the reason, when Relix runs in a container, may not write to its own folder, or has `setcap` permissions. [Update by hand](../README.md#updating) then.
- The request says only that it comes from Relix: no version, numbers, messages or settings. As with any request, GitHub sees the IP address of your server.
- If GitHub can't be reached, Relix tries again an hour later and shows no error.
- Turn it off at the bottom of the Server health page, or in the [API](api.md#new-versions).
- Builds you make yourself don't check, because they have no version number.

## Contacts

The Contacts page lists the people in the phone's address book, and the ones you add yourself. WhatsApp sends the address book when you link a number and keeps it up to date.

- **Add contact** saves a name and number in Relix, for that linked number only. It doesn't appear on the phone, and the name is stored [encrypted](configuration.md#encryption).
- **The pencil** changes someone's name in Relix and their labels. They are the same as the [name and labels](#chat-names-and-labels) in the inbox.
- **The bin** removes a contact you added. People in the phone's address book can only be removed on the phone.
- **Pick contacts** fills in recipients for a broadcast, a mention or a group. Filter by label first to select everyone who has it.

Only message people who expect it: WhatsApp blocks numbers that send unwanted broadcasts.

## Broadcasts

A broadcast sends one message to up to 10,000 people, one after another. It runs on the server: you can close the page, and it goes on after a restart of Relix.

1. **Recipients:** type or pick numbers, or choose a CSV file. Excel and Google Sheets can save a list as CSV. The first row holds the names of the columns. If numbers start with 0, enter the country code that replaces it.
2. **Message:** click a tag such as `{name}` to insert the value of that column for each person. The preview shows what everyone gets. Text in braces is always a tag, so a broadcast with one that has no column can't start. You can add a file of up to 50 MB: JPEG, PNG and MP4 show in the chat, others arrive as a document.
3. **Pace:** the pause between messages is a different one each time. The daily limit counts all broadcasts of the number that you haven't deleted. Outside the sending hours the broadcast waits.

The report shows for each person whether the message was sent, delivered or read, or why it failed, and can be downloaded as CSV.

- **Numbers without WhatsApp are skipped**, and don't count towards the daily limit.
- **After 5 failures in a row** Relix pauses the broadcast. Check the number on the phone before you resume.
- **Nobody gets a message twice after a crash.** The one message that was on its way is marked as failed, because it may or may not have arrived.
- **A number sends one broadcast at a time.** Another one waits, unless the first has to wait for its hours or limit.
- **A slow pace lowers the risk of a ban, but doesn't remove it.** Only write to people who expect it.

Messages, values and files are stored [encrypted](configuration.md#encryption), phone numbers are not. The file is deleted when the broadcast ends, the rest when you delete the broadcast.

## Message history

Relix saves the messages of each linked number, so the inbox is still there after a restart. That includes messages sent from the phone, through the API and by the AI.

- **When you link a number**, the phone also sends its recent chats. How far back they go is up to WhatsApp. A number you linked with a version before 1.2.0 has to be removed and linked again to get them.
- **When Relix was off**, Relix gets the missed messages from WhatsApp once the number is connected again, as WhatsApp Web does. The AI doesn't answer the ones older than 15 minutes; webhooks and n8n do get them. A message that can't be read is asked for again, also from the phone, so keep the phone online. The log says how many updates were waiting (`WhatsApp has updates from while Relix was offline`) and which messages couldn't be read.
- **Load older messages**, at the top of a chat, shows older saved messages first and then asks the phone for more. The phone has to be online, and usually only continues from messages it sent when the number was linked. If it sends nothing, remove the number and link it again.
- **The clock button** in the inbox sets how long messages are kept: 30 days unless you change it, or forever. You can also turn saving off, which deletes everything saved. New messages then stay in memory for a day at most.
- **Photos, videos and files aren't saved**, only the information needed to download them from WhatsApp. After a while WhatsApp deletes them, and they open only on the phone.
- **Not saved:** status updates of other people, channels, and the content of view-once messages. Disappearing messages disappear here too.
- **Deleting** a message or chat on the phone removes it here. Removing a number deletes its messages from Relix.

What people write is stored encrypted. See [Encryption](configuration.md#encryption) for what that covers and how to keep the key safe.

## API playground

**Developer → API playground** lists every endpoint from the server's own `/openapi.json`, so it always matches the version you run. Pick one, adjust the values, and send it.

- **Requests are real.** They run on this server and can send messages or change groups. Phone numbers in the example bodies are replaced with your own number, and `DELETE` requests ask for confirmation first.
- **Requests use your dashboard sign-in.** Enter an API key to test what that key is allowed to do. It is kept only until you leave the page.
- **Copied code** contains `YOUR_API_KEY`, never the key you entered.
- **`/ws`** opens a live view of the events your own app would receive.

## Good to know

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

### Texts and translations

Write texts in English, inside `t()` from `@/i18n`. The English text is also the key:

```tsx
t("Save")
t("Remove {name}?", { name })
t("{count} members", { count })
tx("Leave empty to use the webhook from {link}.", { link: <Link to="/integrations">…</Link> })
```

Then add its Indonesian version to `web/src/i18n/id.ts`. The type check fails until you do. A text that changes with a `count` in English also needs a line in `en.ts`.

### Adding a language

1. Copy `web/src/i18n/id.ts` to a file named after the [language code](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Global_attributes/lang), such as `es.ts`, and translate the right-hand side. Keep names in `{braces}` as they are. Texts you leave out appear in English.
2. For texts with a `{count}`, you can give one per plural form: `{ one: "…", other: "…" }`.
3. Add the language to `LANGUAGES` in `web/src/i18n/index.ts`, and its calendar to `CALENDAR_LOCALES` in `web/src/components/date-time-field.tsx`.

Built with Vite, React, React Router, TanStack Query, Tailwind CSS and [shadcn/ui](https://ui.shadcn.com). Add components with `npx shadcn@latest add <name>`.
