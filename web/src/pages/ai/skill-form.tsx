import { useId, useState } from "react"

import { SubmitButton } from "@/components/submit-button"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { api } from "@/lib/api"
import { keys, useAction } from "@/lib/queries"
import type { AiSkill } from "@/lib/types"

/** Creates a skill, or changes the given one. */
export function SkillForm({
  skill,
  onSaved,
}: {
  skill?: AiSkill
  onSaved: () => void
}) {
  const id = useId()
  const [name, setName] = useState(skill?.name ?? "")
  const [instructions, setInstructions] = useState(skill?.instructions ?? "")
  const [allChats, setAllChats] = useState(skill?.all_chats ?? true)
  const save = useAction(
    () =>
      api.saveAiSkill({
        id: skill?.id,
        name: name.trim(),
        instructions,
        all_chats: allChats,
      }),
    {
      success: "Skill saved",
      invalidate: [keys.aiSkills],
      onSuccess: onSaved,
    }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={`${id}-name`}>Name</FieldLabel>
          <Input
            id={`${id}-name`}
            value={name}
            maxLength={60}
            placeholder="Returns"
            autoComplete="off"
            onChange={(event) => setName(event.target.value)}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-text`}>
            What the AI should know or do
          </FieldLabel>
          <Textarea
            id={`${id}-text`}
            rows={8}
            maxLength={20_000}
            className="max-h-[40vh]"
            value={instructions}
            placeholder="Shoes can be returned within 7 days if they weren't worn outside. Ask for the order number first."
            onChange={(event) => setInstructions(event.target.value)}
          />
          <FieldDescription>
            The AI may repeat this to the people it answers, so leave out
            passwords and other secrets.
          </FieldDescription>
        </Field>
        <Field orientation="horizontal">
          <FieldContent>
            <FieldLabel htmlFor={`${id}-all`}>Use in all chats</FieldLabel>
            <FieldDescription>
              {allChats
                ? "Every reply takes this into account."
                : "Only in chats where you choose it, with the robot button in the inbox."}
            </FieldDescription>
          </FieldContent>
          <Switch
            id={`${id}-all`}
            checked={allChats}
            onCheckedChange={setAllChats}
          />
        </Field>
        <SubmitButton
          pending={save.isPending}
          disabled={!name.trim() || !instructions.trim()}
        >
          Save skill
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
