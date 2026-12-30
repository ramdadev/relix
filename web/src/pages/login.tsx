import { useState } from "react"
import { Navigate, useLocation } from "react-router"

import { LanguageMenu } from "@/components/language-menu"
import { Logo } from "@/components/logo"
import {
  NewPasswordFields,
  PasswordField,
  passwordError,
} from "@/components/password-fields"
import { SubmitButton } from "@/components/submit-button"
import { FullPagePreloader } from "@/components/preloader"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { FieldGroup } from "@/components/ui/field"
import { t } from "@/i18n"
import { ApiError, auth } from "@/lib/api"
import { useAuth } from "@/lib/auth"

export function LoginPage() {
  const state = useAuth()
  const location = useLocation()

  if (state.status === "signed-in") {
    return <Navigate to={location.state?.from ?? "/"} replace />
  }

  if (state.status === "loading") return <FullPagePreloader />

  return (
    <main className="grid min-h-svh place-items-center bg-background p-4">
      <div className="absolute top-3 right-3">
        <LanguageMenu />
      </div>
      {state.status === "error" && (
        <AuthCard title={t("Can't open Relix")} description={state.message}>
          <Button onClick={auth.load}>{t("Try again")}</Button>
        </AuthCard>
      )}
      {state.status === "setup" && <SetupForm />}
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

function SetupForm() {
  const { pending, error, onSubmit } = useAuthForm(async (form) => {
    const password = String(form.get("password"))
    const problem = passwordError(password, String(form.get("repeat")))
    if (problem) throw new ApiError(problem, 400)
    await auth.setup(password, String(form.get("key") ?? "").trim())
  })
  const wrongKey = error?.status === 401

  return (
    <AuthCard
      title={t("Set a master password")}
      description={t("You'll enter it each time you open this dashboard.")}
    >
      <form onSubmit={onSubmit}>
        <FieldGroup>
          <PasswordField
            label={t("API key")}
            name="key"
            autoComplete="off"
            description={t(
              "Shows that this server is yours; you only need it this once. It is api_key in relix.yaml, or else in the file relix-api.key next to the database."
            )}
            error={wrongKey ? t("That key wasn't accepted.") : undefined}
            autoFocus
          />
          <NewPasswordFields error={wrongKey ? undefined : error?.message} />
          <SubmitButton pending={pending}>{t("Set password")}</SubmitButton>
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
      title={t("Sign in to Relix")}
      description={t("Enter the master password for this dashboard.")}
    >
      <form onSubmit={onSubmit}>
        <FieldGroup>
          <PasswordField
            label={t("Master password")}
            name="password"
            autoComplete="current-password"
            description={t(
              "Forgot it? Run relix reset-password on the server."
            )}
            error={
              error?.status === 401
                ? t(
                    "Wrong password. If you forgot it, run relix reset-password on the server."
                  )
                : error?.message
            }
            autoFocus
          />
          <SubmitButton pending={pending}>{t("Sign in")}</SubmitButton>
        </FieldGroup>
      </form>
    </AuthCard>
  )
}
