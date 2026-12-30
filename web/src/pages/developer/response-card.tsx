import { CircleAlertIcon, DownloadIcon, FileIcon } from "lucide-react"
import { useEffect } from "react"

import { CodeBlock } from "@/components/code-block"
import { MediaPlayer } from "@/components/media-player"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import {
  Attachment,
  AttachmentAction,
  AttachmentActions,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
} from "@/components/ui/attachment"
import { Badge } from "@/components/ui/badge"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Spinner } from "@/components/ui/spinner"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { t } from "@/i18n"
import type { ApiResponse } from "@/lib/api"
import { formatBytes } from "@/lib/format"

const statusVariant = (status: number) =>
  status < 300 ? "success" : status < 500 ? "warning" : "destructive"

export function ResponseCard({
  response,
  error,
  pending,
  example,
}: {
  response?: ApiResponse
  error: Error | null
  pending: boolean
  example?: unknown
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("Response")}</CardTitle>
        <CardDescription className="tabular-nums" aria-live="polite">
          {pending
            ? t("Waiting for the server…")
            : response
              ? `${Math.round(response.ms)} ms · ${formatBytes(response.size)}`
              : error
                ? t("The request failed.")
                : example !== undefined
                  ? t("An example. Send the request to see the real one.")
                  : t("Send the request to see it here.")}
        </CardDescription>
        <CardAction>
          {pending ? (
            <Spinner />
          ) : (
            response && (
              <Badge variant={statusVariant(response.status)}>
                {response.status} {response.statusText}
              </Badge>
            )
          )}
        </CardAction>
      </CardHeader>
      <CardContent>
        {error ? (
          <Alert variant="destructive">
            <CircleAlertIcon />
            <AlertTitle>{t("No response")}</AlertTitle>
            <AlertDescription>{error.message}</AlertDescription>
          </Alert>
        ) : response ? (
          <Tabs defaultValue="body">
            <TabsList>
              <TabsTrigger value="body">{t("Body")}</TabsTrigger>
              <TabsTrigger value="headers">{t("Headers")}</TabsTrigger>
            </TabsList>
            <TabsContent value="body">
              <ResponseBody response={response} />
            </TabsContent>
            <TabsContent value="headers">
              <CodeBlock
                label="headers"
                code={response.headers
                  .map(([name, value]) => `${name}: ${value}`)
                  .join("\n")}
              />
            </TabsContent>
          </Tabs>
        ) : (
          example !== undefined && (
            <CodeBlock
              json
              label="example"
              code={
                typeof example === "string"
                  ? example
                  : JSON.stringify(example, null, 2)
              }
            />
          )
        )}
      </CardContent>
    </Card>
  )
}

function ResponseBody({ response }: { response: ApiResponse }) {
  const { text, isJson, fileUrl, type, size } = response

  useEffect(() => {
    if (!fileUrl) return
    return () => URL.revokeObjectURL(fileUrl)
  }, [fileUrl])

  if (size === 0) {
    return (
      <div className="text-sm text-muted-foreground">
        {t("The server sent an empty body.")}
      </div>
    )
  }
  if (!fileUrl) return <CodeBlock label="response" code={text} json={isJson} />

  const kind = type.split("/")[0]

  // Always saved, never opened: a received HTML file would run on this origin.
  function save() {
    const link = document.createElement("a")
    link.href = fileUrl!
    link.download = "response"
    link.click()
  }

  return (
    <div className="flex flex-col items-start gap-3">
      {kind === "image" && (
        <img
          src={fileUrl}
          alt={t("Response")}
          className="max-h-96 max-w-full rounded-sm border bg-white object-contain"
        />
      )}
      {(kind === "audio" || kind === "video") && (
        <MediaPlayer kind={kind} src={fileUrl} />
      )}
      <Attachment size="sm">
        <AttachmentMedia>
          <FileIcon />
        </AttachmentMedia>
        <AttachmentContent>
          <AttachmentTitle>{type || t("File")}</AttachmentTitle>
          <AttachmentDescription>{formatBytes(size)}</AttachmentDescription>
        </AttachmentContent>
        <AttachmentActions>
          <AttachmentAction aria-label={t("Save response")} onClick={save}>
            <DownloadIcon />
          </AttachmentAction>
        </AttachmentActions>
      </Attachment>
    </div>
  )
}
