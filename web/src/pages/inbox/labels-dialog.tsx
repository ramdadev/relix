import { PencilIcon, PlusIcon, TagsIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { ChatLabel } from "@/components/chat-label"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { QueryState } from "@/components/query-state"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { t } from "@/i18n"
import { api } from "@/lib/api"
import { keys, useAction, useLabels } from "@/lib/queries"
import type { Label } from "@/lib/types"
import { LabelForm } from "@/pages/inbox/label-form"

/** Creates, changes and deletes the labels themselves. */
export function LabelsDialog() {
  const labels = useLabels()
  const [editing, setEditing] = useState<string>() // a label ID, or "new"
  const close = () => setEditing(undefined)

  return (
    <Dialog onOpenChange={close}>
      <DialogTrigger
        render={
          <Button
            variant="outline"
            size="icon-sm"
            aria-label={t("Manage labels")}
            title={t("Manage labels")}
          />
        }
      >
        <TagsIcon />
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("Labels")}</DialogTitle>
          <DialogDescription>
            {t("Sort your chats with labels. Only you see them, in Relix.")}
          </DialogDescription>
        </DialogHeader>
        <QueryState query={labels}>
          {(all) => (
            <div className="-mx-1 flex max-h-[60vh] flex-col gap-2 overflow-y-auto p-1">
              {all.map((label) =>
                editing === label.id ? (
                  <LabelForm
                    key={label.id}
                    label={label}
                    onSaved={close}
                    onCancel={close}
                  />
                ) : (
                  <LabelRow
                    key={label.id}
                    label={label}
                    onEdit={() => setEditing(label.id)}
                  />
                )
              )}
              {editing === "new" ? (
                <LabelForm onSaved={close} onCancel={close} />
              ) : (
                <Button
                  variant="outline"
                  className="self-start"
                  onClick={() => setEditing("new")}
                >
                  <PlusIcon data-icon="inline-start" />
                  {t("New label")}
                </Button>
              )}
            </div>
          )}
        </QueryState>
      </DialogContent>
    </Dialog>
  )
}

function LabelRow({ label, onEdit }: { label: Label; onEdit: () => void }) {
  const remove = useAction(() => api.deleteLabel(label.id), {
    success: t("Label deleted"),
    invalidate: [keys.labels],
  })
  return (
    <div className="flex items-center gap-1">
      <span className="min-w-0 flex-1">
        <ChatLabel label={label} />
      </span>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t("Edit {name}", { name: label.name })}
        onClick={onEdit}
      >
        <PencilIcon />
      </Button>
      <ConfirmDialog
        title={t("Delete “{name}”?", { name: label.name })}
        description={t(
          "It is also removed from the chats that have it. The chats stay."
        )}
        action={t("Delete label")}
        onConfirm={() => remove.mutateAsync()}
        trigger={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("Delete {name}", { name: label.name })}
          >
            <Trash2Icon />
          </Button>
        }
      />
    </div>
  )
}
