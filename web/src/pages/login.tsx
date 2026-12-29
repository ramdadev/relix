import { useState } from "react"
import { Navigate, useLocation } from "react-router"

import { Logo } from "@/components/logo"
import {
  NewPasswordFields,
  PasswordField,
  passwordError,
} from "@/components/password-fields"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { FieldDescription, FieldGroup } from "@/components/ui/field"
import { Spinner } from "@/components/ui/spinner"
import { ApiError, auth } from "@/lib/api"
import { useAuth } from "@/lib/auth"

export function LoginPage() {
  const state = useAuth()
  const location = useLocation()

  if (state.status === "signed-in") {
    return <Navigate to={location.state?.from ?? "/"} replace />
  }

  return (
    <main className="grid min-h-svh place-items-center bg-background p-4">
      {state.status === "loading" && <Spinner />}
      {state.status === "error" && (
        <AuthCard title="Can't open Relix" description={state.message}>
          <Button onClick={auth.load}>Try again</Button>
        </AuthCard>
      )}
      {state.status === "setup" && (
        <SetupForm needsApiKey={state.needsApiKey} />
      )}
      {state.status === "signed-out" && <SignInForm />}
    </main>
  )
}

function AuthCard({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: React.ReactNode
}) {
  return (
    <Card className="w-full max-w-sm">
      <title>{`${title} · Relix`}</title>
      <CardHeader>
        <Logo className="mb-2 size-10" />
        <CardTitle>
          <h1>{title}</h1>
        </CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  )
}

/** Runs a form action and keeps its pending and error state. */
function useAuthForm(action: (form: FormData) => Promise<void>) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<ApiError>()

  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setPending(true)
    setError(undefined)
    try {
      await action(new FormData(event.currentTarget))
    } catch (reason) {
      setError(reason as ApiError)
      setPending(false)
    }
  }
  return { pending, error, onSubmit }
}

function SetupForm({ needsApiKey }: { needsApiKey: boolean }) {
  const { pending, error, onSubmit } = useAuthForm(async (form) => {
    const password = String(form.get("password"))
    const problem = passwordError(password, String(form.get("repeat")))
    if (problem) throw new ApiError(problem, 400)
    await auth.setup(password, String(form.get("key") ?? "").trim())
  })
  const wrongKey = error?.status === 401

  return (
    <AuthCard
      title="Set a master password"
      description="You'll enter it each time you open this dashboard."
    >
      <form onSubmit={onSubmit}>
        <FieldGroup>
          {needsApiKey && (
            <PasswordField
              label="API key"
              name="key"
              autoComplete="off"
              description="The api_key value in relix.yaml. You only need it this once."
              error={wrongKey ? "That key wasn't accepted." : undefined}
              autoFocus
            />
          )}
          <NewPasswordFields
            error={wrongKey ? undefined : error?.message}
            autoFocus={!needsApiKey}
          />
          {!needsApiKey && (
            <FieldDescription>
              Apps that use the API will need a key from now on. You can create
              one under Device settings.
            </FieldDescription>
          )}
          <SubmitButton pending={pending}>Set password</SubmitButton>
        </FieldGroup>
      </form>
    </AuthCard>
  )
}

function SignInForm() {
  const { pending, error, onSubmit } = useAuthForm((form) =>
    auth.login(String(form.get("password")))
  )
  return (
    <AuthCard
      title="Sign in to Relix"
      description="Enter the master password for this dashboard."
    >
      <form onSubmit={onSubmit}>
        <FieldGroup>
          <PasswordField
            label="Master password"
            name="password"
            autoComplete="current-password"
            description="Forgot it? Run relix reset-password on the server."
            error={
              error?.status === 401
                ? "Wrong password. If you forgot it, run relix reset-password on the server."
                : error?.message
            }
            autoFocus
          />
          <SubmitButton pending={pending}>Sign in</SubmitButton>
        </FieldGroup>
      </form>
    </AuthCard>
  )
}
