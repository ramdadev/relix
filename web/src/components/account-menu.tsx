import {
  BellIcon,
  BellOffIcon,
  KeyRoundIcon,
  LanguagesIcon,
  LogOutIcon,
  MonitorIcon,
  MoonIcon,
  SunIcon,
  UserIcon,
} from "lucide-react"
import { useState } from "react"

import { LanguageOptions } from "@/components/language-menu"
import {
  NewPasswordFields,
  PasswordField,
  passwordError,
} from "@/components/password-fields"
import { SubmitButton } from "@/components/submit-button"
import { useTheme } from "@/components/theme-provider"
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
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { FieldGroup } from "@/components/ui/field"
import { t } from "@/i18n"
import { auth } from "@/lib/api"
import { clearDrafts } from "@/lib/drafts"
import { useAction } from "@/lib/queries"
import { setSound, useSound } from "@/lib/sound"

export function AccountMenu() {
  const [changing, setChanging] = useState(false)
  const signOut = useAction(auth.logout, { onSuccess: clearDrafts })
  const sound = useSound()

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <Button
              variant="outline"
              size="icon"
              className="size-9 bg-card"
              aria-label={t("Account and appearance")}
            />
          }
        >
          <UserIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent className="min-w-60" align="end">
          <DropdownMenuGroup>
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                <LanguagesIcon />
                {t("Language")}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent className="min-w-44">
                <LanguageOptions />
              </DropdownMenuSubContent>
            </DropdownMenuSub>
            <ThemeSubmenu />
            <DropdownMenuCheckboxItem
              checked={sound}
              onCheckedChange={setSound}
            >
              {sound ? <BellIcon /> : <BellOffIcon />}
              {t("Sound for new messages")}
            </DropdownMenuCheckboxItem>
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuGroup>
            <DropdownMenuItem onClick={() => setChanging(true)}>
              <KeyRoundIcon />
              {t("Change password")}
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => signOut.mutate()}>
              <LogOutIcon />
              {t("Sign out")}
            </DropdownMenuItem>
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={changing} onOpenChange={setChanging}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("Change master password")}</DialogTitle>
            <DialogDescription>
              {t("Other browsers will have to sign in again.")}
            </DialogDescription>
          </DialogHeader>
          <ChangePasswordForm onDone={() => setChanging(false)} />
        </DialogContent>
      </Dialog>
    </>
  )
}

function ThemeSubmenu() {
  const { theme, setTheme } = useTheme()
  return (
    <DropdownMenuSub>
      <DropdownMenuSubTrigger>
        <SunIcon className="dark:hidden" />
        <MoonIcon className="hidden dark:block" />
        {t("Theme")}
      </DropdownMenuSubTrigger>
      <DropdownMenuSubContent className="min-w-40">
        <DropdownMenuRadioGroup value={theme} onValueChange={setTheme}>
          <DropdownMenuRadioItem value="light">
            <SunIcon />
            {t("Light")}
          </DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="dark">
            <MoonIcon />
            {t("Dark")}
          </DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="system">
            <MonitorIcon />
            {t("System")}
          </DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuSubContent>
    </DropdownMenuSub>
  )
}

function ChangePasswordForm({ onDone }: { onDone: () => void }) {
  const [error, setError] = useState<string>()
  const change = useAction(
    ({ current, next }: { current: string; next: string }) =>
      auth.changePassword(current, next),
    { success: t("Password changed"), onSuccess: onDone }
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
          label={t("Current password")}
          name="current"
          autoComplete="current-password"
        />
        <NewPasswordFields error={error} />
        <SubmitButton pending={change.isPending}>
          {t("Change password")}
        </SubmitButton>
      </FieldGroup>
    </form>
  )
}
