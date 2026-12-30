import { LanguagesIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { language, languages, setLanguage, t } from "@/i18n"

/** The languages to choose from, for use inside a menu. */
export function LanguageOptions() {
  return (
    <DropdownMenuRadioGroup value={language} onValueChange={setLanguage}>
      {languages.map(({ value, name }) => (
        <DropdownMenuRadioItem key={value} value={value} lang={value}>
          {name}
        </DropdownMenuRadioItem>
      ))}
    </DropdownMenuRadioGroup>
  )
}

/** A button of its own, for pages without the account menu. */
export function LanguageMenu() {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button variant="ghost" size="icon" aria-label={t("Language")} />
        }
      >
        <LanguagesIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent className="min-w-44" align="end">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{t("Language")}</DropdownMenuLabel>
          <LanguageOptions />
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
