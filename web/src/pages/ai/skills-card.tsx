import { PencilIcon, PlusIcon, Trash2Icon } from "lucide-react"
import { useState } from "react"

import { ConfirmDialog } from "@/components/confirm-dialog"
import { QueryState } from "@/components/query-state"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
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
import { keys, useAction, useAiSkills } from "@/lib/queries"
import type { AiSkill } from "@/lib/types"
import { SkillForm } from "@/pages/ai/skill-form"

export function SkillsCard() {
  const skills = useAiSkills()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Skills")}</CardTitle>
        <CardDescription>
          {t(
            "What the AI knows, such as prices or how returns work. Use a skill in all chats, or only for some people and groups."
          )}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <QueryState query={skills} rows={2}>
          {(all) => (
            <div className="flex flex-col gap-3">
              {all.map((skill) => (
                <SkillRow key={skill.id} skill={skill} />
              ))}
              <SkillDialog
                trigger={
                  <Button variant="outline" className="self-start">
                    <PlusIcon data-icon="inline-start" />
                    {t("New skill")}
                  </Button>
                }
              />
            </div>
          )}
        </QueryState>
      </CardContent>
    </Card>
  )
}

function SkillRow({ skill }: { skill: AiSkill }) {
  const remove = useAction(() => api.deleteAiSkill(skill.id), {
    success: t("Skill deleted"),
    invalidate: [keys.aiSkills],
  })
  return (
    <div className="flex items-center gap-1">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-sm font-medium">{skill.name}</span>
          <Badge variant={skill.all_chats ? "secondary" : "outline"}>
            {skill.all_chats ? t("All chats") : t("Chosen chats")}
          </Badge>
        </div>
        <p className="truncate text-sm text-muted-foreground">
          {skill.instructions}
        </p>
      </div>
      <SkillDialog
        skill={skill}
        trigger={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("Edit {name}", { name: skill.name })}
          >
            <PencilIcon />
          </Button>
        }
      />
      <ConfirmDialog
        title={t("Delete “{name}”?", { name: skill.name })}
        description={t(
          "The AI no longer uses it, also in the chats that chose it."
        )}
        action={t("Delete skill")}
        onConfirm={() => remove.mutateAsync()}
        trigger={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("Delete {name}", { name: skill.name })}
          >
            <Trash2Icon />
          </Button>
        }
      />
    </div>
  )
}

function SkillDialog({
  skill,
  trigger,
}: {
  skill?: AiSkill
  trigger: React.ReactElement
}) {
  const [open, setOpen] = useState(false)
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={trigger} />
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{skill ? t("Edit skill") : t("New skill")}</DialogTitle>
          <DialogDescription>
            {t("Takes effect from the next message.")}
          </DialogDescription>
        </DialogHeader>
        <SkillForm skill={skill} onSaved={() => setOpen(false)} />
      </DialogContent>
    </Dialog>
  )
}
