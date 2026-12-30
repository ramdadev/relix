import type { Messages } from "@/i18n"

/** English needs no file of its own, except for texts that change with a count. */
export default {
  "{count} numbers": { one: "{count} number", other: "{count} numbers" },
  "of {count} numbers": {
    one: "of {count} number",
    other: "of {count} numbers",
  },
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
  "{count} hours": { one: "{count} hour", other: "{count} hours" },
  "{count} numbers start with 0.": {
    one: "{count} number starts with 0.",
    other: "{count} numbers start with 0.",
  },
  "{count} people get a message.": {
    one: "{count} person gets a message.",
    other: "{count} people get a message.",
  },
  "{count} rows are left out, because this isn't a phone number with country code: {examples}":
    {
      one: "{count} row is left out, because this isn't a phone number with country code: {examples}",
      other:
        "{count} rows are left out, because this isn't a phone number with country code: {examples}",
    },
  "{count} rows repeat a number, so some people get more than one message.": {
    one: "{count} row repeats a number, so someone gets more than one message.",
    other:
      "{count} rows repeat a number, so some people get more than one message.",
  },
  "{count} people have an empty cell for a tag in the message, so that part stays blank.":
    {
      one: "{count} person has an empty cell for a tag in the message, so that part stays blank.",
      other:
        "{count} people have an empty cell for a tag in the message, so that part stays blank.",
    },
  "connection lost {count} times": {
    one: "connection lost {count} time",
    other: "connection lost {count} times",
  },
  "{count} requests delivered.": {
    one: "{count} request delivered.",
    other: "{count} requests delivered.",
  },
  "{count} messages passed on.": {
    one: "{count} message passed on.",
    other: "{count} messages passed on.",
  },
  "{count} scheduled messages are late": {
    one: "{count} scheduled message is late",
    other: "{count} scheduled messages are late",
  },
  "{count} broadcasts were paused because of a problem": {
    one: "{count} broadcast was paused because of a problem",
    other: "{count} broadcasts were paused because of a problem",
  },
  "{count} broadcasts running": {
    one: "{count} broadcast running",
    other: "{count} broadcasts running",
  },
  "{count} scheduled ones failed or were missed in the last 24 hours": {
    one: "{count} scheduled one failed or was missed in the last 24 hours",
    other: "{count} scheduled ones failed or were missed in the last 24 hours",
  },
  "Already sent {count} times, so use a higher number.": {
    one: "Already sent once, so use a higher number.",
    other: "Already sent {count} times, so use a higher number.",
  },
} satisfies Messages
