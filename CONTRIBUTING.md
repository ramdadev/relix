# Contributing to Relix

Thanks for helping out. Bug reports, ideas, documentation fixes and code are all welcome, in English or Indonesian.

## Report a bug or suggest something

[Open an issue](https://github.com/ramdadev/relix/issues/new/choose). For a larger change, do this before you write code, so we can agree on the approach first.

**Never post** your `relix.db`, `relix.key`, `relix-api.key`, API keys, phone numbers, QR codes or pairing codes. Anyone with your `relix.db` can use your linked WhatsApp accounts. Check logs and screenshots for these before you share them.

Found a security problem? Don't open a public issue. See [SECURITY.md](SECURITY.md).

## Set up

You need [Go](https://golang.org/dl/) 1.26 or later and [Node.js](https://nodejs.org/) 22.22 or later. Fork the repository, then:

```bash
git clone https://github.com/<your-username>/relix.git
cd relix

cd web && npm ci && npm run build && cd ..
go run . serve
```

Open `http://localhost:8080`. To see dashboard changes as you make them, run `npm run dev` in `web/` as well. See [Developing the dashboard](docs/dashboard.md#developing).

Use a spare number if you test with a real WhatsApp account. WhatsApp can restrict accounts that use unofficial clients.

## Where things are

| Path | Contents |
|------|----------|
| `cmd/`, `config/` | Commands and configuration |
| `internal/server/` | HTTP API, sign-in, OpenAPI spec, MCP server |
| `internal/whatsapp/` | WhatsApp connections, storage, scheduler, queue, AI settings |
| `internal/ai/`, `internal/chatwoot/`, `internal/n8n/` | Clients for outside services |
| `web/` | Dashboard: React, React Router, Tailwind CSS, shadcn/ui |
| `docs/` | Documentation |

## Make a change

1. Create a branch from `main`.
2. Keep the pull request to one topic.
3. Add a test when you fix a bug or change behavior in the Go code.
4. Update the documentation if users will notice the change.
5. Run the checks below, then open a pull request that says what changed and why.

**API endpoints.** A new or changed endpoint also needs an entry in `internal/server/openapi.go`, which feeds the API playground and Swagger UI, and in `docs/api.md`.

**Database.** Relix supports SQLite and PostgreSQL. Write queries with `?` and pass them through `m.rewrite(...)`. Encrypt what people write with `m.vault` before storing it.

**Dashboard.** Use the shadcn/ui components in `web/src/components/ui` instead of plain HTML controls. Put texts in `t()` and add their Indonesian version, as described in [Texts and translations](docs/dashboard.md#texts-and-translations). Check your change in light and dark mode, and on a phone-sized screen.

**Formatting.** Use `gofmt` for Go and `npm run format` in `web/`. A few older Go files aren't formatted yet; please leave their unrelated lines alone.

**Commit messages** start with a type, such as `feat:`, `fix:` or `docs:`.

## Checks

```bash
go vet ./...
go test -race ./...

cd web
npm run lint
npm run build
```

No WhatsApp account is needed. GitHub runs the same checks on every pull request, and also runs the storage tests on PostgreSQL. To do that yourself:

```bash
docker run -d --rm --name relix-pg -e POSTGRES_PASSWORD=test -p 127.0.0.1:15432:5432 postgres:16
RELIX_TEST_POSTGRES=postgres://postgres:test@localhost:15432/postgres go test ./internal/whatsapp
docker stop relix-pg
```

## License

By contributing, you agree that your work is released under the [MIT License](LICENSE).
