# Security

## Report a problem

Please don't open a public issue. Use [Report a vulnerability](https://github.com/ramdadev/relix/security/advisories/new) instead, which only the maintainers can read. Describe what an attacker could do and how to reproduce it, and leave out real keys, phone numbers and database files.

## Supported versions

Fixes go into the latest release.

## Running Relix safely

- Set a master password right after installing, and use HTTPS if the server is reachable from the internet. See [Dashboard](docs/dashboard.md#master-password).
- Protect `relix.db`, `relix.yaml` and `relix-api.key`. They hold your WhatsApp sessions and keys.
- Protect `relix.key`, which decrypts the stored messages, and keep its backup apart from the database. See [Encryption](docs/configuration.md#encryption).
