import { KeyRoundIcon, LogOutIcon, UserIcon } from "lucide-react"
import { useState } from "react"

import {
  NewPasswordFields,
  PasswordField,
  passwordError,
} from "@/components/password-fields"
import { SubmitButton } from "@/components/submit-button"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { FieldGroup } from "@/components/ui/field"
import { auth } from "@/lib/api"
import { useAction } from "@/lib/queries"

export function AccountMenu() {
  const [changing, setChanging] = useState(false)
  const signOut = useAction(auth.logout)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="ghost" size="icon" aria-label="Account" />}
        >
          <UserIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent className="min-w-52" align="end">
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => setChanging(true)}>
              <KeyRoundIcon />
              Change password
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => signOut.mutate()}>
              <LogOutIcon />
              Sign out
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={changing} onOpenChange={setChanging}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Change master password</DialogTitle>
            <DialogDescription>
              Other browsers will have to sign in again.
            </DialogDescription>
          </DialogHeader>
          <ChangePasswordForm onDone={() => setChanging(false)} />
        </DialogContent>
      </Dialog>
    </>
  )
}

function ChangePasswordForm({ onDone }: { onDone: () => void }) {
  const [error, setError] = useState<string>()
  const change = useAction(
    ({ current, next }: { current: string; next: string }) =>
      auth.changePassword(current, next),
    { success: "Password changed", onSuccess: onDone }
  )

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        const form = new FormData(event.currentTarget)
        const next = String(form.get("password"))
        const problem = passwordError(next, String(form.get("repeat")))
        setError(problem)
        if (!problem)
          change.mutate({ current: String(form.get("current")), next })
      }}
    >
      <FieldGroup>
        <PasswordField
          label="Current password"
          name="current"
          autoComplete="current-password"
        />
        <NewPasswordFields error={error} />
        <SubmitButton pending={change.isPending}>Change password</SubmitButton>
      </FieldGroup>
    </form>
  )
}
