import type { Messages } from "@/i18n"

/** English needs no file of its own, except for texts that change with a count. */
export default {
  "{count} numbers": { one: "{count} number", other: "{count} numbers" },
  "{count} contacts": { one: "{count} contact", other: "{count} contacts" },
  "Add {count} contacts": {
    one: "Add {count} contact",
    other: "Add {count} contacts",
  },
  "{count} minutes left": {
    one: "{count} minute left",
    other: "{count} minutes left",
  },
  "{count} hours left": {
    one: "{count} hour left",
    other: "{count} hours left",
  },
  "The phone shares statuses with {count} selected people only. Change that on the phone to use another choice here.":
    {
      one: "The phone shares statuses with {count} selected person only. Change that on the phone to use another choice here.",
      other:
        "The phone shares statuses with {count} selected people only. Change that on the phone to use another choice here.",
    },
  "{count} days": { one: "{count} day", other: "{count} days" },
  "{count} minutes": { one: "{count} minute", other: "{count} minutes" },
  "{count} seconds": { one: "{count} second", other: "{count} seconds" },
  "{count} members": { one: "{count} member", other: "{count} members" },
  "{count} followers": {
    one: "{count} follower",
    other: "{count} followers",
  },
  "{count} replies since the server started.": {
    one: "{count} reply since the server started.",
    other: "{count} replies since the server started.",
  },
  "Send to {count} people?": {
    one: "Send to {count} person?",
    other: "Send to {count} people?",
  },
} satisfies Messages
