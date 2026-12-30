import { ChevronDownIcon } from "lucide-react"
import { useId, useState } from "react"

import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible"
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
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { api } from "@/lib/api"
import { useAction } from "@/lib/queries"
import type { AiChange, AiState } from "@/lib/types"
import type { CurrentAi } from "@/pages/ai/draft"

const PROVIDERS = [
  { value: "anthropic", label: "Claude" },
  { value: "openai", label: "OpenAI-compatible" },
] as const

const CLAUDE_MODELS = [
  { value: "claude-haiku-5-5", label: "Haiku 5.5" },
  { value: "claude-sonnet-5-6", label: "Sonnet 5.6" },
  { value: "claude-opus-5-6", label: "Opus 5.6" },
]

const SERVICES = [
  { value: "", label: "OpenAI" },
  { value: "https://api.groq.com/openai/v1", label: "Groq" },
  { value: "https://api.mistral.ai/v1", label: "Mistral" },
  { value: "http://localhost:11434/v1", label: "Ollama" },
]

export function SettingsCard({
  state,
  current,
  draft,
  onDraft,
  onSaved,
}: {
  state: AiState
  current: CurrentAi
  draft: AiChange
  onDraft: (draft: AiChange) => void
  onSaved: (state: AiState) => void
}) {
  const id = useId()
  const { values, change, sameService, hasSavedKey, keyRequired } = current
  const isClaude = values.provider === "anthropic"
  const edit = (next: AiChange) => onDraft({ ...draft, ...next })

  const save = useAction(
    (extra: AiChange) => api.setAi({ ...change, ...extra }),
    {
      success: (_, extra) =>
        extra.enabled ? "Auto-reply is on" : "AI settings saved",
      onSuccess: onSaved,
    }
  )

  function chooseProvider(provider: "anthropic" | "openai") {
    // A model, address and key only make sense for the provider they were entered for.
    const saved = provider === state.provider
    edit({
      provider: saved ? undefined : provider,
      model: saved ? undefined : "",
      base_url: saved ? undefined : "",
      api_key: undefined,
      max_tokens: undefined,
    })
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Settings</CardTitle>
        <CardDescription>
          Messages are sent to the provider you choose, under your own account.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            const { submitter } = event.nativeEvent as SubmitEvent
            const turnOn = submitter?.dataset.turnOn !== undefined
            save.mutate(turnOn ? { enabled: true } : {})
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel>Provider</FieldLabel>
              <ToggleGroup
                aria-label="Provider"
                variant="outline"
                className="flex-wrap"
                value={[values.provider]}
                onValueChange={([value]) =>
                  value &&
                  value !== values.provider &&
                  chooseProvider(value as "anthropic" | "openai")
                }
              >
                {PROVIDERS.map(({ value, label }) => (
                  <ToggleGroupItem
                    key={value}
                    value={value}
                    className="aria-pressed:bg-primary aria-pressed:text-primary-foreground"
                  >
                    {label}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
            </Field>

            {!isClaude && (
              <Field>
                <FieldLabel htmlFor={`${id}-url`}>API address</FieldLabel>
                <Input
                  id={`${id}-url`}
                  value={values.base_url}
                  placeholder="https://api.openai.com/v1"
                  pattern="\s*https?://.+"
                  title="Starts with http:// or https://"
                  autoComplete="off"
                  onChange={(event) => edit({ base_url: event.target.value })}
                />
                <Suggestions
                  label="Services"
                  items={SERVICES}
                  current={values.base_url}
                  onChoose={(base_url) => edit({ base_url })}
                />
                <FieldDescription>
                  Any service with an OpenAI-style chat API. The address is
                  opened from the Relix server, so localhost means that machine.
                </FieldDescription>
              </Field>
            )}

            <Field>
              <FieldLabel htmlFor={`${id}-key`}>API key</FieldLabel>
              <Input
                id={`${id}-key`}
                type="password"
                value={draft.api_key ?? ""}
                placeholder={
                  hasSavedKey ? "Saved. Type a new key to replace it" : ""
                }
                autoComplete="new-password"
                required={keyRequired}
                onChange={(event) =>
                  edit({ api_key: event.target.value || undefined })
                }
              />
              <FieldDescription>
                {!sameService && state.api_key_set
                  ? "The saved key belongs to another service, so this one needs its own."
                  : isClaude
                    ? "Create one in the Claude Console."
                    : "Leave empty if your own server doesn't need one."}
              </FieldDescription>
            </Field>

            <Field>
              <FieldLabel htmlFor={`${id}-model`}>Model</FieldLabel>
              <Input
                id={`${id}-model`}
                value={values.model}
                placeholder={
                  isClaude ? "claude-haiku-5-5" : "The name your provider uses"
                }
                autoComplete="off"
                spellCheck={false}
                pattern=".*\S.*"
                title="Enter a model name"
                required
                onChange={(event) => edit({ model: event.target.value })}
              />
              {isClaude && (
                <>
                  <Suggestions
                    label="Claude models"
                    items={CLAUDE_MODELS}
                    current={values.model}
                    onChoose={(model) => edit({ model })}
                  />
                  <FieldDescription>
                    Haiku is the fastest and cheapest, Opus the most capable.
                  </FieldDescription>
                </>
              )}
            </Field>

            <Field>
              <FieldLabel htmlFor={`${id}-prompt`}>Instructions</FieldLabel>
              <Textarea
                id={`${id}-prompt`}
                rows={6}
                className="max-h-96"
                value={values.system_prompt}
                placeholder="You answer customers of a shoe store in Bandung. We open 9:00 to 21:00. Keep it short and friendly, and say so when you don't know."
                onChange={(event) =>
                  edit({ system_prompt: event.target.value })
                }
              />
              <FieldDescription>
                Who the AI speaks for and how it sounds, in every chat. Put
                longer knowledge in skills.
              </FieldDescription>
            </Field>

            <Field orientation="horizontal">
              <FieldContent>
                <FieldLabel htmlFor={`${id}-groups`}>
                  Answer in groups too
                </FieldLabel>
                <FieldDescription>
                  Replies to every text message, visible to the whole group.
                </FieldDescription>
              </FieldContent>
              <Switch
                id={`${id}-groups`}
                checked={!values.skip_groups}
                onCheckedChange={(on) => edit({ skip_groups: !on })}
              />
            </Field>

            <NumberField
              label="Wait before replying (seconds)"
              description={
                values.reply_delay > 0
                  ? `Waits ${values.reply_delay} to ${values.reply_delay * 2} seconds, at random. Messages sent in the meantime get one reply together.`
                  : "Replies to every message at once."
              }
              min={0}
              max={300}
              value={values.reply_delay}
              onChange={(reply_delay) => edit({ reply_delay })}
            />

            <Collapsible>
              <CollapsibleTrigger
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="group/more -ml-2"
                  />
                }
              >
                Memory and reply length
                <ChevronDownIcon
                  data-icon="inline-end"
                  className="transition-transform group-data-panel-open/more:rotate-180"
                />
              </CollapsibleTrigger>
              <CollapsibleContent>
                <FieldGroup className="pt-4">
                  <NumberField
                    label="Messages to remember"
                    description="Per person, counting the AI's own replies."
                    value={values.max_history}
                    onChange={(max_history) => edit({ max_history })}
                  />
                  <NumberField
                    label="Forget a chat after (minutes)"
                    description="Without a new message, the next one starts fresh."
                    value={Math.max(1, Math.round(values.history_ttl / 60))}
                    onChange={(minutes) =>
                      edit({ history_ttl: minutes && minutes * 60 })
                    }
                  />
                  <NumberField
                    key={values.provider}
                    label="Token limit per reply"
                    description={
                      isClaude
                        ? "Claude's thinking counts too, so leave it some room."
                        : "Replies longer than this are cut off."
                    }
                    value={
                      draft.max_tokens ??
                      (values.provider === state.provider
                        ? state.max_tokens
                        : isClaude
                          ? 4096
                          : 1024)
                    }
                    onChange={(max_tokens) => edit({ max_tokens })}
                  />
                </FieldGroup>
              </CollapsibleContent>
            </Collapsible>

            {sameService && state.headers.length > 0 && (
              <FieldDescription className="break-words">
                Also sends these headers: {state.headers.join(", ")}. Change
                them through the API.
              </FieldDescription>
            )}

            <div className="flex flex-wrap gap-2">
              {!state.enabled && (
                <SubmitButton pending={save.isPending} data-turn-on="">
                  Save and turn on
                </SubmitButton>
              )}
              <SubmitButton
                variant={state.enabled ? "default" : "outline"}
                pending={save.isPending && state.enabled}
                disabled={save.isPending || Object.keys(change).length === 0}
              >
                Save
              </SubmitButton>
            </div>
          </FieldGroup>
        </form>
      </CardContent>
    </Card>
  )
}

function Suggestions({
  label,
  items,
  current,
  onChoose,
}: {
  label: string
  items: { value: string; label: string }[]
  current: string
  onChoose: (value: string) => void
}) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5">
      {items.map((item) => (
        <Button
          key={item.value}
          type="button"
          size="xs"
          variant={item.value === current ? "secondary" : "outline"}
          aria-pressed={item.value === current}
          onClick={() => onChoose(item.value)}
        >
          {item.label}
        </Button>
      ))}
    </div>
  )
}

/** Reports whole numbers from min to max, and undefined for anything else. */
function NumberField({
  label,
  description,
  value,
  min = 1,
  max,
  onChange,
}: {
  label: string
  description: string
  value: number
  min?: number
  max?: number
  onChange: (value: number | undefined) => void
}) {
  const id = useId()
  const [text, setText] = useState(String(value))
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input
        id={id}
        type="number"
        inputMode="numeric"
        min={min}
        max={max}
        step={1}
        required
        value={text}
        onChange={(event) => {
          setText(event.target.value)
          const next = Number(event.target.value)
          const valid =
            event.target.value !== "" &&
            Number.isInteger(next) &&
            next >= min &&
            next <= (max ?? Infinity)
          onChange(valid ? next : undefined)
        }}
      />
      <FieldDescription>{description}</FieldDescription>
    </Field>
  )
}
