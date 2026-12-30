import { HistoryIcon } from "lucide-react"
import { useId, useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { QueryState } from "@/components/query-state"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import { keys, useAction, useHistorySettings } from "@/lib/queries"
import type { HistorySettings } from "@/lib/types"

const PERIODS = [7, 30, 90, 365]

const periodLabel = (days: number) =>
  days === 0 ? t("Forever") : t("{count} days", { count: days })

export function HistoryDialog() {
  const [open, setOpen] = useState(false)
  const settings = useHistorySettings()

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={
          <Button
            variant="outline"
            size="icon-sm"
            aria-label={t("Message history settings")}
          />
        }
      >
        <HistoryIcon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Message history")}</DialogTitle>
          <DialogDescription>
            {t(
              "Applies to all your numbers. Messages on the phone are never touched."
            )}
          </DialogDescription>
        </DialogHeader>
        <QueryState query={settings}>
          {(saved) => (
            <HistoryForm saved={saved} onDone={() => setOpen(false)} />
          )}
        </QueryState>
      </DialogContent>
    </Dialog>
  )
}

function HistoryForm({
  saved,
  onDone,
}: {
  saved: HistorySettings
  onDone: () => void
}) {
  const id = useId()
  const [draft, setDraft] = useState(saved)
  const [confirming, setConfirming] = useState(false)
  const update = useAction(() => api.setHistory(draft), {
    success: t("Message history settings saved"),
    invalidate: [keys.history],
    onSuccess: onDone,
  })

  const stops = saved.save && !draft.save
  const shortens =
    draft.save &&
    draft.days > 0 &&
    (saved.days === 0 || draft.days < saved.days)
  const periods = PERIODS.includes(saved.days)
    ? PERIODS
    : [...PERIODS, saved.days].filter(Boolean).toSorted((a, b) => a - b)

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        if (stops || shortens) setConfirming(true)
        else update.mutate()
      }}
    >
      <FieldGroup>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor={`${id}-save`}>{t("Save messages")}</FieldLabel>
            <FieldDescription>
              {t(
                "Stored encrypted in the Relix database. When off, they are kept in memory for a day at most and are gone after a restart."
              )}
            </FieldDescription>
          </FieldContent>
          <Switch
            id={`${id}-save`}
            checked={draft.save}
            onCheckedChange={(save) => setDraft({ ...draft, save })}
          />
        </Field>
        {draft.save && (
          <Field>
            <FieldLabel id={`${id}-days`}>{t("Keep them for")}</FieldLabel>
            <ToggleGroup
              aria-labelledby={`${id}-days`}
              variant="outline"
              className="flex-wrap"
              value={[String(draft.days)]}
              onValueChange={([days]) =>
                days && setDraft({ ...draft, days: Number(days) })
              }
            >
              {[...periods, 0].map((days) => (
                <ToggleGroupItem
                  key={days}
                  value={String(days)}
                  className="aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                >
                  {periodLabel(days)}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </Field>
        )}
        <SubmitButton
          pending={update.isPending}
          disabled={draft.save === saved.save && draft.days === saved.days}
        >
          {t("Save")}
        </SubmitButton>
      </FieldGroup>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={
          stops ? t("Delete all saved messages?") : t("Delete older messages?")
        }
        description={
          stops
            ? t(
                "Every message Relix has saved is deleted, for all your numbers. They stay on the phone."
              )
            : t(
                "Messages older than {period} are deleted from Relix, for all your numbers. They stay on the phone.",
                { period: periodLabel(draft.days) }
              )
        }
        action={t("Delete and save")}
        onConfirm={() => update.mutateAsync()}
      />
    </form>
  )
}
