import { useId } from "react"

import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"

const MIN_LENGTH = 8
const MAX_BYTES = 72

export function passwordError(password: string, repeat: string) {
  if ([...password].length < MIN_LENGTH)
    return `Use at least ${MIN_LENGTH} characters.`
  if (new TextEncoder().encode(password).length > MAX_BYTES)
    return "That password is too long."
  if (password !== repeat) return "The passwords don't match."
}

export function PasswordField({
  label,
  description,
  error,
  ...props
}: React.ComponentProps<typeof Input> & {
  label: string
  description?: string
  error?: string
}) {
  const id = useId()
  return (
    <Field data-invalid={!!error || undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input
        id={id}
        type="password"
        aria-invalid={!!error || undefined}
        required
        {...props}
      />
      {error ? (
        <FieldError>{error}</FieldError>
      ) : (
        description && <FieldDescription>{description}</FieldDescription>
      )}
    </Field>
  )
}

/** The new password and its repeat, named `password` and `repeat`. */
export function NewPasswordFields({
  error,
  autoFocus,
}: {
  error?: string
  autoFocus?: boolean
}) {
  return (
    <>
      <PasswordField
        label="New password"
        name="password"
        autoComplete="new-password"
        description={`At least ${MIN_LENGTH} characters.`}
        autoFocus={autoFocus}
      />
      <PasswordField
        label="Repeat password"
        name="repeat"
        autoComplete="new-password"
        error={error}
      />
    </>
  )
}
