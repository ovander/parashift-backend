# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [4.1.0] - 2026-12-28

Feature release. **Upgrading from v4.0.4:** no migration; no env change; no web app release needed.
The coming weeks are checked at the first start: look for `automatic drafts` in the log.

### Added

- The schedule no longer runs out. When the server starts and every 24 hours, each of the next 12
  weeks that has no shift is filled from the A/B templates, as drafts for a manager to publish. A
  week with any shift, manual ones included, is never touched.

### Fixed

- Generating a schedule stops with an error when the store or its closed days cannot be read, instead
  of guessing the A/B weeks or planning shifts on a closed day.

## [4.0.4] - 2026-12-28

Security and fix release. **Upgrading from v4.0.3:** no migration; no env change; no web app
release needed. An invite token an employee has already seen stays valid until it expires, 72 hours
after the invite: to cancel one sooner, delete the pending employee record and create it again.

### Security

- `GET /stores/{storeId}/employees` and `/employees/{employeeId}` no longer show employees their
  colleagues' unclaimed invite token and account id; managers and admins still see them.

### Fixed

- "Reset week" deletes Monday to Sunday for every store. The timezone change of ARC-4 moved the
  window one day back for stores west of UTC. Publishing shift templates now stops with an error
  when the store cannot be read, instead of guessing its timezone and A/B weeks.
- Revoking a user's sessions now signs them out everywhere. Since the BFF, a revoked session came
  back at its next token refresh. Signing in again within the same second as the revocation works.
- Approving a leave, or accepting a swap, now succeeds or fails as a whole. An approved leave could
  leave the employee on a shift, and a swap that a rule blocked, or that failed, stayed "accepted".
  When someone else changed an assignment meanwhile, the answer is 409 and nothing is saved.
- A swap that was already accepted, rejected or cancelled can no longer be reviewed again (409).
- The OpenAPI contract described 20 of the 118 operations and a wrong error format. It now covers
  all of them, and tests keep it equal to the router, the Go types and real responses (#26).
- Empty lists are `[]`, never `null` (the caller's schedule, coverage, week templates, opening
  hours, availability, AI suggestions), and the audit log sends `before` and `after` as JSON
  instead of base64.

## [4.0.3] - 2026-12-28

Fix release. **Upgrading from v4.0.2:** no migration; no env change. Deploy it before the web app
release that offers "Publish Week" on a published week.

### Fixed

- Platform admins can sign in to the web app again. Since v2.4.0, `GET /me`, `GET /options`,
  `GET /public-holidays`, `PATCH /me/locale` and `POST /me/sessions/revoke` answered 401 to a user
  with no store, which is every platform admin.
- A week that is already published can be published again. Regenerating it left its new shifts in
  draft, and `POST /plans/{planId}/publish` refused any plan that was not a draft.

## [4.0.2] - 2026-12-28

Fix release. **Upgrading from v4.0.1:** migration 000037 (three indexes, built in the deploy's
migration step; back up the database first); no env change. After the deploy, regenerate the
shifts already generated from 2027-01-04 on (custom range): they carry the wrong A/B week.

### Added

- DB-1: composite indexes on hot-path tenant-scoped columns —
  `shift_assignments(tenant_id, shift_date)`, `audit_logs(tenant_id, created_at)` and a partial
  `employee_qualifications(tenant_id, expiry_date)` — via migration 000037 (#23).
- API-1: machine-readable OpenAPI 3 contract at `internal/apispec/openapi.yaml`, embedded and
  validated in CI (invalid spec fails the build), linked from the README for consumers (#26).

### Changed

- Docs: `CLAUDE.md` describes a change from start to merge, how Graphify and the plugins are used, and
  the scheduling pitfalls.
- API-2: unbounded query windows are now clamped server-side (`weeks` ≤ 104, `days` ≤ 365);
  `per_page` is already capped at 100 by `pagination.Parse`. Documented the one list/query
  convention (pagination, windows, filters) in the README (#27).

### Fixed

- A/B weeks no longer swap after a 53-week year: ISO weeks 53 (2026) and 1 (2027) were both "A" (or
  both "B"), which inverted every schedule from 2027-01-04. 2026 weeks are unchanged. **After the
  deploy:** regenerate shifts already generated from 2027-01-04 on (custom range).
- ARC-4: day/week boundary math now uses the store's timezone instead of UTC /
  `time.Truncate(24h)`, fixing off-by-one near midnight and across DST. New
  `internal/pkg/timeutil` (`Location`, `StartOfDay`, `StartOfWeek`) with DST golden
  tests; wired into shift-slot publishing ("today") and week-assignment reset (#25).

- "Resend invite" for an employee already in Socrate no longer fails with a 500: it returns a
  fresh claim link (`claim_token`, which the web app copies to the clipboard) instead of asking
  Socrate for a magic link, which Parashift does not use. Claiming a link for a record already
  bound to a Socrate account needs a verified e-mail that matches it (report row K5).
- "Resend invite" no longer hands out a claim link whose token it failed to save (a link the
  employee could never claim): every resend path that falls back to a link now fails instead.

## [4.0.1] - 2026-12-23

Security release. **Upgrading from v4.0.0:** no migration, no env change; deploy as usual.

### Security

- Go 1.27.5, `golang.org/x/net` v0.64.0 and OpenTelemetry v1.47.0: fixes ten vulnerabilities
  `govulncheck` reports as reachable (`net/http` and HTTP/2, `crypto/x509`, `encoding/json`,
  `mime/multipart`, the OpenTelemetry SDK; GO-2026-6809 to GO-2026-7052).

### Changed

- Docs: the Socrate compat report and the migration retrospective record the finished cut-over
  (API v4.0.0 in production, old API host, redirect URI and `SOCRATE_REDIRECT_URL` removed; report
  rows S10, D7).

## [4.0.0] - 2026-10-15

The API takes a BFF session only. **Upgrading from v3.0.0:** deploy after web app v3.0.0 (already
live); no migration and no new variable. Afterwards remove `SOCRATE_REDIRECT_URL` from the env
file, the `api.parashift.vandermoten.eu` block from Caddy, and the old `/callback` redirect URI
from app 7 at Socrate.

### Security

- Go 1.27.2 (toolchain, CI, Dockerfile, release workflow) and `golang.org/x/net` v0.60.0: fixes
  eleven standard-library vulnerabilities that `govulncheck` reports as reachable (`net/http` and
  its HTTP/2 implementation, `net/textproto`, `crypto/tls`, `html/template`; GO-2026-6599 to
  GO-2026-6617).

### Removed

- **BREAKING:** `POST /auth/callback`, `/auth/refresh` and `/auth/logout`, the last routes that
  returned tokens to the browser, and `SOCRATE_REDIRECT_URL`, which only they read. `/api/v1`
  takes a BFF session only: a bearer without a session is refused (401). In production the API
  refuses to start without the BFF. A test pins every route outside `/api/v1` (report rows S3,
  K7). Deploy after web app v3.0.0, which no longer calls them.

### Added

- `docs/SOCRATE-MIGRATION-2026-10-01.md`: the retrospective of the move to the new Socrate (final
  shape, sequence, lessons, open items, symptom index). The compat report's status table is
  corrected (S1: the VPS still had the committed secret) and updated (S2, D5).

### Fixed

- `deploy-backend.sh`: the migrations run as the service's user (the unit's `User=`, root when
  unset), which can read the env file, instead of the account that called sudo; the script checks
  that before stopping the service; and a failure at any step after the stop, migrations
  included, switches back to the previous release and restarts the service (it used to leave the
  API stopped).
- `deploy-backend.sh` runs the migrations from `/opt/apps/parashift`: the binary opens
  `file://migrations` relative to its working directory, which was the caller's.

## [3.0.0] - 2026-10-01

Sign-in moves to Socrate through a Backend-for-Frontend. **Upgrading from v2.x** needs `.env`
changes before the release starts (the server refuses to start otherwise): `ENV=production`
replaces `APP_ENV`; `SOCRATE_APP_ID`, `SOCRATE_ADMIN_URL` and `BFF_REDIRECT_URL` are required;
the server listens on `127.0.0.1:$PORT`, so Caddy must proxy to `127.0.0.1`, not `localhost`;
Caddy sends `/api/*`, `/bff/*` and `/auth/*` on the app's own host to the API. Migrations
000033 to 000036 run on deploy. Deploy before web app v3.0.0.

### Fixed

- An API error without an i18n key no longer panics (and answers 500) in production: the
  development guard read `APP_ENV`, which nothing sets, instead of `ENV`.
- `scripts/deploy-backend.sh` health-checks `http://127.0.0.1:$PORT/healthz` (PORT from the
  env file, default 4000) instead of `localhost:8081/health`, which made every deploy roll back,
  and reads the deployed version from `/api/version` instead of starting a second server.
- Dockerfile: Go 1.26.4 (was 1.22, which cannot build the module), version ldflags, port 4000.

### Changed

- Go modules updated to their latest versions: gorm 1.31.2 (from 1.25.12) with
  driver/postgres 1.6.3 and datatypes 1.2.7, chi 5.3.2, sentry-go 0.49.0, golang-migrate
  4.20.1, logrus 1.10.2, lib/pq 1.12.3 and the rest of `go.sum`. golang.org/x/time now needs
  Go 1.26, so `go.mod`'s language version is 1.26 (the toolchain stays 1.27.1).

- Toolchain: Go 1.27.1, pinned by a `toolchain` line in `go.mod` and used by CI, the Dockerfile
  and the release workflow (CI fails if they drift); golangci-lint v2.14.0 (from v2.5.0), built
  with that toolchain. CI now also runs `govulncheck` and checks that `go.mod`/`go.sum` are tidy.
- GitHub Actions on Node 24: `actions/checkout` v5, `actions/setup-go` v6.

- `scripts/push.sh` reads the VPS address (`SSH_USER`, `SSH_HOST`, `SSH_PORT`) from the
  environment or `~/.config/parashift/deploy.env` instead of the repository.

- backendkit v1.15.1 (from v1.8.0). Every call to Socrate goes through `socrate.Client`: the
  `/auth` code exchange, refresh and revocation, and the profile read for auto-link. The app ID
  is `SOCRATE_APP_ID` only (no longer decoded from a service token), and the start-up admin
  probe is replaced by a log line.

### Security

- Four vulnerabilities reachable from Parashift's code, found by the new `govulncheck` job:
  pgx 5.11.0 (SQL injection via placeholder confusion, GO-2026-5004), grpc 1.84.0 (HTTP/2 memory
  exhaustion, GO-2026-6348), OpenTelemetry 1.46.0 (OTLP response memory exhaustion,
  GO-2026-4985; SDK PATH hijacking, GO-2026-4394). The tracer resource now uses semconv
  v1.43.0, the SDK's schema: with the old v1.26.0 the merge fails and traces would lose
  `service.name`.

- The role comes from the token's `app_roles[SOCRATE_CLIENT_ID]`, never its top-level `role`:
  a Socrate global admin is no longer a Parashift platform admin unless Socrate makes them an
  admin of Parashift's app (report S4).
- Production configuration is checked at start-up: `ENV` must be set explicitly;
  `SOCRATE_APP_ID` and `SOCRATE_ADMIN_URL` are required; Socrate URLs are absolute, without a
  trailing slash, https where public; `SOCRATE_ISSUER` (now optional) must equal
  `SOCRATE_BASE_URL`. The server listens on `127.0.0.1` in production (`BIND_ADDR`), and
  `/api/v1/debug/token` is served only with `ENV=development` (report K2–K4, S6, S7).
- The per-IP rate limits on `/auth/*` and `/claim` key on one address resolved by the server
  (`X-Forwarded-For` trusted from a loopback peer only, rightmost entry), so a browser can no
  longer pick its own bucket; the same address is sent to Socrate on the calls made on a
  user's behalf (client attribution, report S5).
- Auto-link by e-mail on first sign-in only uses an address Socrate has verified (report S8).

### Added

- Backend-for-Frontend sign-in, additive: `/bff/login`, `/bff/callback`, `/bff/session` and
  `/bff/logout` run the authorization-code flow with PKCE on the server and keep the tokens in
  an in-memory session; the browser gets an HttpOnly `__Host-parashift_session` cookie and a
  CSRF token. `/api/v1` takes the session (CSRF on unsafe methods, one refresh per session) or,
  during the transition, a bearer. New settings `BFF_REDIRECT_URL` (required in production),
  `BFF_COOKIE_NAME`, `BFF_SESSION_IDLE_TTL`, `BFF_SESSION_ABSOLUTE_TTL`,
  `BFF_INSECURE_COOKIE`. The invite claim checks the session's verified e-mail (report S9).

- Repository kit for the public release: README rewritten (badges, an environment table checked
  against the code, accurate architecture, API, security and deployment sections), AGPL-3.0
  licence, `CONTRIBUTING.md`, `SECURITY.md`, `CODEOWNERS`, pull-request and issue templates,
  and a release workflow that publishes Linux binaries and the changelog section for a
  `vX.Y.Z` tag. The notes from the first build moved to `docs/history/`.

- `CLAUDE.md` (sources of truth, hard rules, local gate, git workflow) and this changelog.
- CI fails a pull request that adds or changes a Go file that is not gofmt-formatted.
