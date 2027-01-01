# Gexec: Specification

Status: **living document**, first written on 2026-12-24 from the code and the
planning notes. Module `github.com/gexec/gexec`.

> This file says what Gexec is and how it is built, precisely enough for a
> person or an agent to work on it without reading every package first. The
> rules of working in the repository are in [AGENTS.md][agents-md]. Statements
> are marked **(exists)**, **(partial)** or **(planned)** where the code does
> not yet match the target. If code and this file disagree, do not pick
> silently: open an issue labelled `decision` and take the most conservative,
> reversible option meanwhile.

## Contents

1. Vision, goals, non-goals, glossary
2. Repository, binaries and stack
3. Architecture rules
4. Domain model
5. Execution
6. Terraform and OpenTofu remote state
7. Identity: authentication (Dex, OIDC, tokens, SCIM)
8. Authorization (OpenFGA)
9. Job queue and dispatch
10. Storage: database, files, secrets
11. API conventions
12. Frontend
13. Internationalisation
14. Rate limiting
15. Observability and operations
16. Deployment modes and Helm chart
17. Local development (mise daemons)
18. Configuration reference (shape)
19. Testing, CI/CD, conventions
20. Roadmap and decisions

---

## 1. Vision, goals, non-goals, glossary

### 1.1 Vision

Gexec is a **generic execution platform**. It runs Ansible playbooks, Terraform
and OpenTofu configurations and, in principle, any script whose toolchain can be
provided through [asdf][asdf] plugins, in a controlled, audited and permissioned
way. It fills the same space as AWX, Ansible Tower or Semaphore, but treats
Terraform and OpenTofu as first-class citizens (including remote state) and is
not limited to Ansible.

### 1.2 Goals

1. **One binary to start, a cluster to scale.** The server embeds everything it
   needs (frontend, authorization, identity provider, job queue, file storage on
   disk, SQLite). The same binary scales out by swapping each embedded part for
   an external service (§16).
2. **One contract.** `openapi/v1.yaml` is the source of truth for the server
   stubs, the TypeScript client and every external client (CLI, SDKs).
3. **Do not own identity.** Passwords, MFA and social login belong to an
   identity provider (§7). Gexec consumes OIDC and SCIM.
4. **Relationship-based authorization** for everything that is not the plain
   "who are you" question (§8).
5. **Runners run anywhere.** The server never executes user code. Runners dial
   out, claim work, run it in a sandbox and stream the output back, so they work
   behind NAT or a firewall in any remote location without inbound ports (§5.3).
6. **Runs are reproducible and auditable.** Every execution records who started
   it, what exactly ran (revision, template, inputs, tool versions) and its
   complete output.
7. **Operable.** Health, metrics, structured logs, graceful shutdown, safe
   upgrades, a Helm chart.

### 1.3 Non-goals

- No own user database for credentials: no passwords, no sessions backed by
  local login, no MFA, no password reset (§7.1).
- No role system in the database; roles are relations in OpenFGA (§8).
- No inline execution in API handlers; the server only schedules (§5).
- No second API style: REST and OpenAPI only.
- No CI replacement: Gexec executes infrastructure and configuration jobs, it
  does not build artifacts or run test matrices.
- No hosting of the Terraform provider or module registry (state storage only).
- The language SDKs do **not** live here (§2.1). The CLI does.

### 1.4 Glossary

| Term                    | Meaning                                                                                                                                         |
| ----------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| **Project**             | The unit of ownership and permission. Holds repositories, inventories, environments, credentials, templates, schedules, runners and executions. |
| **Repository**          | A Git (or other) source with a branch and a credential.                                                                                         |
| **Inventory**           | The set of hosts for Ansible, or a static input for other executors.                                                                            |
| **Environment**         | Named values and secrets passed to an execution as variables or environment variables.                                                          |
| **Credential**          | A stored secret (SSH key, login/password, token, shell snippet) used for repositories, inventories or executions. Encrypted at rest.            |
| **Template**            | A reusable definition of what to run: executor, repository, path, inventory, environment, credentials, surveys and vaults.                      |
| **Survey**              | Questions asked at launch time, turned into variables.                                                                                          |
| **Schedule**            | A cron expression that launches a template.                                                                                                     |
| **Execution**           | One run of a template with its output, status and events.                                                                                       |
| **Runner**              | An agent that connects to the server, claims executions and runs them in a sandbox. Global or project scoped.                                   |
| **Executor**            | The tool kind of a template: `ansible`, `terraform`, `opentofu`, `asdf`.                                                                        |
| **Sandbox**             | The isolation driver of a runner: `host`, `bubblewrap`, `container`, `kubernetes`.                                                              |
| **State**               | A Terraform/OpenTofu state document stored by Gexec (§6).                                                                                       |
| **Subject**             | A user, a group or a token; the left side of an authorization check.                                                                            |
| **Embedded / external** | A backing service running inside the server process, or reached over the network.                                                               |

---

## 2. Repository, binaries and stack

### 2.1 Delivery targets

| Target                                                     | Home                                                                                                            |
| ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Server, runner, web UI, OpenAPI contract, Helm chart, docs | this repository                                                                                                 |
| Command line client `gexec-client`                         | **this repository** (`cmd/gexec-client`, `pkg/command/client`), versioned and released together with the server |
| Language SDKs (Go, Python, TypeScript, …)                  | **own repositories** when they exist, generated from `openapi/v1.yaml`                                          |

Unlike services whose CLI lives in a dedicated repository, Gexec keeps its CLI
here: operators use it next to the runner on the same machines, and CLI, server
and runner share one release train. Consequences:

- The CLI talks to the server only through the public API, using the generated
  client. It must not import server internals (`pkg/store`, `pkg/authz`, …); a
  lint rule enforces the import boundary.
- The CLI authenticates like every other client: OIDC device authorization flow
  for people, access tokens for automation (§7). The local password login of
  `profile login` goes away with local authentication **(partial)**.
- The CLI states the API version it needs and refuses a server that is too old.
- The OpenAPI document is a published artifact (attached to every release) so
  that SDK repositories can generate against a tagged version.
- Breaking changes of the contract follow §11. SDK repositories must not need
  server internals.

### 2.2 Binaries

Thin `cmd/<binary>/main.go`, all logic in `pkg/`.

| Binary         | Role                                                                                                                                                                                         |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `gexec-server` | REST API, embedded web UI, embedded Dex, embedded OpenFGA, embedded queue, runner dispatch gateway (WebSocket), SCIM, remote state, metrics and health listener, scheduler and cleanup jobs. |
| `gexec-runner` | Executes jobs, **anywhere**: it dials out to the server, so it also works behind NAT or a firewall in a remote location (§5.3). Holds no database access, no authorization data.             |
| `gexec-client` | Command line client for the API: projects, templates, executions with live output, runners, tokens, users and groups. Part of this repository (§2.1).                                        |

Both are static (`CGO_ENABLED=0`, `netgo`), one `gexec-server` image contains
the frontend. SQLite therefore must be the pure Go driver.

### 2.3 Stack

| Layer          | Choice                                                                            |
| -------------- | --------------------------------------------------------------------------------- |
| Backend        | Go ≥ 1.25, `go-chi/chi`, `uptrace/bun`, `oapi-codegen`, cobra + viper, `log/slog` |
| Database       | SQLite (default, embedded), PostgreSQL, MySQL/MariaDB                             |
| Authentication | OIDC relying party; Dex embedded by default, any OIDC provider instead (§7)       |
| Authorization  | OpenFGA embedded by default, external optional (§8)                               |
| Queue          | embedded NATS by default; external NATS (§9)                                      |
| Files          | local filesystem or S3 compatible object storage (AWS S3, RustFS, …) (§10.2)      |
| Frontend       | Vue 3 (`<script setup>`), Vite, TypeScript, Pinia, Tailwind 4, Reka UI, vue-i18n  |
| Tooling        | mise (tools and daemons), go-task, golangci-lint, revive, Vitest                  |

---

## 3. Architecture rules

1. **The database is the source of truth.** Everything that must not be lost
   (executions, state, schedules, tokens) is committed to the database. The
   queue only carries wake-ups and live data; losing it never loses work (§9).
2. **Every external dependency sits behind an interface** with an embedded or
   fake implementation: `authz.Checker`, `queue.Broker`, `upload.Upload`,
   `sandbox.Sandbox`, `store.Store`. Tests use the fakes (`mock.go`); there is
   no network in unit tests.
3. **Embedded is a first-class mode, not a toy.** An embedded part must be
   correct for a single replica and must **refuse** to run when more than one
   server replica would share it (§16.3).
4. **Server and runner are separate trust zones.** The runner receives only what
   an execution needs, resolved and decrypted for that run, over an
   authenticated connection. It never sees the database or other projects.
5. **Handlers are thin.** HTTP glue → validation (`pkg/validate`) → store /
   authz → response. No business logic in the router.
6. **Authorization fails closed** and is declared per operation in the OpenAPI
   document (§8.3).
7. **Secrets are never logged and never returned** after creation; the `file://`
   and `base64://` prefixes work for every secret setting (`config.Value()`).
8. **Stable seams for horizontal scale.** No in-memory state is authoritative.
   Per-process caches are allowed only if they are safe to lose and to be stale
   for a bounded time.

### 3.1 Data flow of an execution

```
client ──POST /projects/{p}/executions──▶ server
   server: authz check ─▶ resolve template ─▶ insert execution (status=waiting)
   server: publish wake-up ──▶ queue ──▶ (any server replica)
runner ◀══ WebSocket (job.assign) ══ dispatch hub of the replica the runner is on
runner: claim (DB lease) ─▶ prepare sandbox ─▶ run ─▶ stream output + events
server: persist output chunks, status, events ─▶ fan out to UIs (SSE/WebSocket)
```

### 3.2 Package map

| Package                     | Responsibility                                                                       |
| --------------------------- | ------------------------------------------------------------------------------------ |
| `pkg/api`                   | Generated OpenAPI types and server interfaces, handlers (`v1`)                       |
| `pkg/authn`                 | OIDC relying party and claim mapping (§7.2)                                          |
| `pkg/authz`                 | The only importer of OpenFGA; `Checker`, embedded and external backends, `model.fga` |
| `pkg/command`               | cobra commands for `server`, `runner` and `client`                                   |
| `pkg/config`                | Configuration structs and `Value()` secret resolution                                |
| `pkg/dispatch`              | Runner WebSocket hub, assignment protocol, watchdog                                  |
| `pkg/executor`              | Per-executor preparation (checkout, inventory, vault, resolve, stream)               |
| `pkg/frontend`              | Embedded build output of the web UI                                                  |
| `pkg/dex` _(planned)_       | Embedded Dex: config translation, mounting, storage                                  |
| `pkg/i18n` _(planned)_      | Message catalogs, locale negotiation                                                 |
| `pkg/metrics`, `pkg/health` | Prometheus metrics, probes                                                           |
| `pkg/middleware`            | Authentication, current context, logging, rate limiting                              |
| `pkg/migrations`            | Timestamped bun migrations                                                           |
| `pkg/model`, `pkg/store`    | Models and the database access layer                                                 |
| `pkg/queue`                 | `Broker` with embedded NATS and external NATS, durable job queue on JetStream        |
| `pkg/ratelimit` _(planned)_ | Limiter with memory and Redis stores                                                 |
| `pkg/sandbox`               | `host`, `bubblewrap`, `container`, `kubernetes` isolation                            |
| `pkg/scheduler`             | Cron triggering with catch-up window                                                 |
| `pkg/scim`                  | SCIM 2.0 endpoint                                                                    |
| `pkg/secret`                | Encryption of secrets at rest                                                        |
| `pkg/state` _(planned)_     | Terraform HTTP backend: versions, locks, encryption                                  |
| `pkg/token`                 | JWT issuing and parsing, access token handling                                       |
| `pkg/upload`                | `file` and `s3` drivers                                                              |
| `pkg/validate`              | ozzo-validation helpers                                                              |

---

## 4. Domain model

All ids are ULIDs (`varchar(26)`), models live in `pkg/model` with bun tags.

| Entity                                                                                                       | Notes                                                                                                                                             |
| ------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| `users`                                                                                                      | Mirror of an identity: `id`, `ref` (OIDC `sub` or SCIM external id), `login`, `email`, `name`, `active`, `locale`. **No password column** (§7.1). |
| `user_auths`                                                                                                 | Link between a user and an upstream identity (issuer + subject, login, email).                                                                    |
| `user_tokens`                                                                                                | Access tokens of a user, stored hashed, with name, scopes, expiry, last use.                                                                      |
| `groups`                                                                                                     | Mirror of an IdP/SCIM group.                                                                                                                      |
| `user_groups`, `user_projects`, `group_projects`                                                             | **Legacy** membership tables of the pre-OpenFGA model; replaced by tuples (§8.4). Retained only for migration.                                    |
| `projects`                                                                                                   | Owner of everything below.                                                                                                                        |
| `repositories`, `inventories`, `environments` (+ `environment_values`, `environment_secrets`), `credentials` | Inputs of templates.                                                                                                                              |
| `templates` (+ `template_surveys`, `template_vaults`, `template_values`)                                     | What to run.                                                                                                                                      |
| `schedules`                                                                                                  | Cron triggers, with `last_run`/`next_run`.                                                                                                        |
| `executions`, `outputs`                                                                                      | Runs and their output, chunked and sequenced.                                                                                                     |
| `runners`                                                                                                    | Registered runners, token hash, connection id, last seen.                                                                                         |
| `events`                                                                                                     | Audit trail, append-only.                                                                                                                         |
| `states`, `state_versions`, `state_locks` _(planned)_                                                        | Terraform/OpenTofu state (§6).                                                                                                                    |
| `outbox` _(planned if needed)_                                                                               | Only if a change must publish a durable event; today the execution row itself is the durable queue entry.                                         |

Deletion: projects are soft-deleted first, hard-deleted by the cleanup job after
a retention period; executions and outputs follow the same retention of the
cleanup.

---

## 5. Execution

### 5.1 Executors

| Executor    | Runs                                | Inputs                                                                            |
| ----------- | ----------------------------------- | --------------------------------------------------------------------------------- |
| `ansible`   | `ansible-playbook`                  | playbook path, inventory, extra vars, vault, limit, tags, check/diff modes        |
| `terraform` | `terraform init/plan/apply/destroy` | working directory, variables, workspace, backend (§6), plan/apply/destroy action  |
| `opentofu`  | `tofu …`                            | same as Terraform                                                                 |
| `asdf`      | any command                         | `.tool-versions` plus a command; asdf installs the plugins and versions on demand |

Adding an executor means implementing `pkg/executor` preparation and registering
an image setting (`sandbox.images.<executor>`); no change to the queue, dispatch
or UI contract.

### 5.2 Lifecycle

`waiting → starting → running → success | failed | cancelled | timeout`, plus
`approval` **(planned)** for plan-then-apply flows.

- The execution row is the **durable queue entry**. A runner claims it with a
  conditional update (lease: `runner_id`, `claimed_at`, heartbeat). Only one
  runner can win.
- The **watchdog** (`pkg/dispatch`) returns executions whose lease expired to
  `waiting`; a runner that disappears never strands a job.
- Cancellation is a status request the runner honors; timeouts are enforced on
  the runner and verified by the watchdog.
- Output is stored in sequenced chunks, so reconnecting UIs and runners resume
  without gaps or duplicates (`pkg/dispatch/protocol.go` **(exists)**).
- A runner that cannot reach the server keeps results in a local outbox and
  replays them after reconnect **(exists)**.

### 5.3 Runners: remote by design

The runner is what makes Gexec useful for real infrastructure: playbooks and
plans must run **where the targets are reachable**, which is rarely where the
server lives. Runners therefore run anywhere (another datacenter, a cloud VPC, a
customer site, a home lab, a laptop) and need nothing but outbound HTTPS.

**Connectivity**

- **Outbound only.** The runner dials the server
  (`wss://<server.host>/runners/connect`), never the other way round. No inbound
  port, no VPN, no port forwarding, no public address. NAT and firewalls are not
  a problem.
- It honours `HTTPS_PROXY`/`NO_PROXY`, a custom CA bundle (`runner.ca`) and TLS
  verification is on by default (off only with an explicit development flag).
  The load balancer in front must pass WebSockets and keep idle connections
  longer than the ping interval; no stickiness is required, any replica can
  serve any runner (§9.4).
- **Keepalive and recovery.** Pings detect connections that a NAT or middlebox
  silently dropped; the runner reconnects with backoff and jitter and resumes
  its session by sequence number. Results produced while offline wait in a local
  outbox and are replayed **(exists)**. A running execution continues during a
  disconnect; the lease (`runner.lease`) decides how long the server waits
  before it hands the job to another runner (§5.2).
- **Everything goes through the server.** Job assignment, output, status and,
  for Terraform and OpenTofu, remote state (§6) all use this one outbound
  connection or the same HTTPS endpoint, so a runner behind NAT needs no other
  route back. Only what the _job itself_ touches must be reachable from the
  runner: the Git host of the repository, package mirrors, the managed hosts or
  cloud APIs.

**Identity and registration**

- A runner token is created by an admin (global runner) or a project maintainer
  (project runner), through UI, API or CLI. It is shown once, stored hashed,
  revocable and rotatable without losing the runner's identity. A one-time
  registration token that is exchanged for a per-runner credential is
  **planned**.
- Global runners serve all projects and are managed by platform admins; project
  runners serve one project only, so a customer or team can bring its own
  network location.
- On connect the runner reports its **capabilities**: OS and architecture,
  sandbox driver, available executors and tool versions, and its `runner.tags`
  (for example `site=berlin`, `network=dmz`). Templates select runners by tags
  **(planned)**; the server never assigns work a runner cannot do.

**Execution**

- Per job the server sends the resolved inputs; secrets are decrypted for that
  run only, travel over TLS, live in memory or a private tmpfs and are removed
  with the workspace. A runner never receives data of projects it does not
  serve.
- Sandbox drivers: `host` (development only), `bubblewrap`, `container` (docker
  or podman), `kubernetes` (one pod per execution, pod template overrides).
  Production defaults to `container` or `kubernetes`.
- Tool images are configured per executor, with a fallback image; asdf-based
  toolchains are resolved inside the sandbox. In air-gapped sites the images and
  asdf mirrors come from a local registry (`sandbox.images.*`).
- The runner has its own health and metrics listener and, when started in
  Kubernetes, scales as a plain Deployment; concurrency per runner is
  `runner.concurrency`.

---

## 6. Terraform and OpenTofu remote state **(planned)**

Gexec implements the Terraform **HTTP backend** protocol, which Terraform and
OpenTofu both speak, so that state is stored by Gexec without a plugin.

- Endpoint `/api/v1/projects/{project}/states/{state}/http` (GET, POST, DELETE
  for the document; LOCK and UNLOCK methods or the configured equivalents).
- **Automatic wiring:** for terraform and opentofu templates the runner injects
  the backend configuration through `TF_HTTP_*` environment variables with a
  short-lived, execution-scoped credential; no backend block is needed in the
  user's code. Users who run Terraform on their own machines authenticate with
  an access token (§7.5). **Documented exception:** the HTTP backend client can
  only send basic authentication, so the state endpoints (and only they) will
  also accept `Authorization: Basic` with an access token as the password; the
  username is ignored and an identity provider password is never accepted.
  Nothing of this exists in the code yet.
- **Storage:** metadata, version list and lock in the database (`states`,
  `state_versions`, `state_locks`); the document itself goes through
  `pkg/upload` (filesystem or object storage), **encrypted at rest** with the
  key from `encrypt.passphrase` (`pkg/secret`), content-addressed by checksum.
  Small states may be stored inline in the database (`state.inline_max`).
- **Versions:** every write creates an immutable version; the previous N
  versions (`state.retain`) are kept and can be restored. Reads of old versions
  are authorized like reads of the state.
- **Locking:** one lock per state, owner and lock info recorded, stale locks
  forcibly releasable by users with `can_unlock`. Lock acquisition is a single
  conditional database statement so it is correct across replicas.
- **Permissions:** relations `can_read_state`, `can_write_state`, `can_unlock`
  on the `state` type (§8.2). Reading a state means reading secrets in it, so it
  is a separate, stricter permission than viewing the project.
- States can be imported and exported (JSON), and are listed in the UI with
  version history and lock status. Sensitive values are never rendered in the
  UI.

---

## 7. Identity: authentication

### 7.1 Principle

**Gexec does not implement authentication.** No password hashing, no login form,
no reset flow, no MFA. A user is whoever an OIDC provider says they are. Three
ways in:

| Way           | For                              | Mechanism                                             |
| ------------- | -------------------------------- | ----------------------------------------------------- |
| Browser login | humans                           | OIDC authorization code flow with PKCE (§7.2)         |
| Access token  | automation, CLI, SDKs, Terraform | Opaque tokens issued by Gexec, bound to a user (§7.5) |
| Runner token  | runners                          | Static secret per runner (§5.3)                       |
| SCIM bearer   | the IdP provisioning             | Static secret (§7.6)                                  |

This **removes** the local admin password and `/auth/login` as a login method
**(partial: both exist today)**. First-start bootstrapping is done through the
IdP (§7.3) or by designating the initial admin subject (`admin.subjects`, §8.5),
or by the bootstrap local Dex user created from `admin.*`
(`admin.password_policy`, see Users and Dex).

### 7.2 `pkg/authn`: keep it, but shrink it

**Decision: keep `pkg/authn`, reduce it to a single OIDC relying party, and put
embedded Dex behind it.**

Reasoning. Dex already normalizes GitHub, GitLab, Gitea, Google, Microsoft,
LDAP, SAML, generic OIDC and more into one OIDC interface with consistent
claims. Maintaining per-provider OAuth2 userinfo parsers in Gexec
(`extractGithubUser`, `extractGitlabUser`, `extractGiteaUser`,
`extractGoogleUser`, `provider.go`) duplicates that and becomes dead code once
Dex is the default. The part worth keeping is the **relying party** and, for
Entra ID, the **claim handling**.

Target shape of `pkg/authn`:

- **Generic OIDC RP** (`coreos/go-oidc`, `golang.org/x/oauth2`): discovery from
  an issuer URL, authorization code + PKCE, `state` and `nonce`, ID token
  verification against the JWKS, refresh handling where offered, logout
  (RP-initiated when the IdP advertises `end_session_endpoint`).
- **Claim profiles**, selected per provider (`profile:`), mapping claims to the
  internal `User` (`sub`, login, email, name, locale, groups):
  - `generic` (default, standard claims and a configurable groups claim),
  - `dex` (Dex's claim set, `groups` from connectors),
  - `entraid` (**keep, native**): `oid`/`tid`, `preferred_username`, `groups`
    claim and the _group overage_ case (more than ~200 groups → Microsoft Graph
    lookup), tenant restriction, v2.0 endpoints,
  - `keycloak`, `authentik`, `kanidm` are `generic` with documented claim names
    (no code, only docs and tested config examples).
- **Remove** the GitHub, GitLab, Gitea and Google OAuth2-only paths. These
  providers are used through Dex connectors. The interface stays small enough
  that adding a profile is ~50 lines.
- **Providers are configured** in `config/auth.yml`; multiple providers may be
  active, the UI shows a button per provider (`/auth/providers`). With embedded
  Dex enabled, an implicit provider named after Dex is added.
- **Session:** after the callback, Gexec creates its own signed session token
  (`pkg/token`, short expiry, refreshable by re-validating against the IdP where
  possible) in a `HttpOnly`, `Secure`, `SameSite=Lax` cookie for the web UI. API
  clients use access tokens (§7.5). The same middleware accepts both and yields
  a `current.User` with its subject id for authorization.
- **Just-in-time provisioning** on first login (`auth.provision: allow`);
  `require-preprovisioned` rejects logins of users SCIM has not created (§7.6).
  SCIM users are matched by the ordered list `auth.link_by` (`sub,email` for
  external issuers, `email` with embedded Dex, `upn` for Entra ID).

### 7.3 Embedded Dex (default)

The server embeds [Dex][dex] as a Go library (`github.com/dexidp/dex/server`),
not as a sidecar.

- **Mount point:** `{server.root}/dex` on the main listener; issuer
  `{server.host}/dex`. No additional port. Gexec registers itself as a static
  client with a generated or configured secret, redirect URI
  `{server.host}/api/v1/auth/{provider}/callback`.
- **Configuration:** Gexec's `auth.dex.*` settings (connectors in
  `auth.dex.connectors`) are translated into Dex's `server.Config`. Connectors
  are plain Dex connector definitions, so the entire Dex connector catalogue is
  available without Gexec code. Secrets use `file://` / `base64://`.
- **Storage:** Dex keeps clients, refresh tokens, sessions and signing keys in
  the **same database as Gexec**, always. `pkg/authn/dex/store` implements Dex's
  whole `storage.Storage` interface on bun for SQLite, PostgreSQL and MariaDB,
  on one table `dex_objects` (kind, id, JSON data, expiry, version) that a
  normal migration creates. It needs no driver of its own and no CGO, so the
  static `CGO_ENABLED=0` binary supports every database. Updates compare a
  version and run again when they lost against a concurrent one. Signing keys
  rotate and are shared across replicas through that table. Dex's own
  conformance suite (`storage/conformance`) runs against the store on SQLite,
  PostgreSQL and MariaDB; a Dex update that changes the `Storage` interface
  breaks the build on purpose and the suite must pass again before it is merged.
- **Bootstrapping:** with no connector configured, Dex runs with a static local
  password connector (`auth.dex.static_users`) **only** when
  `auth.dex.development: true` or when explicitly enabled; the server warns
  loudly. Production configures at least one real connector. The first admin is
  identified by subject or email (§8.5) or is the bootstrap local Dex user
  (`admin.*`); a password is never stored in Gexec.
- **Branding** of the Dex login pages is fixed by the project and has no
  settings: the product name, the logo and the favicon come from the project and
  are embedded in the binary (`pkg/authn/dex/web.go`, `pkg/authn/dex/brand/`),
  served from the Dex mount at `theme/logo.svg` and `theme/favicon.svg`.
- **Replicas:** safe with more than one replica because all state is in the
  shared database. It is **not** safe with the SQLite store (§16.3).

**How users get into Gexec in embedded mode.** With `auth.dex.local_users`
(default `true`) Dex's built-in password connector (`enablePasswordDB`) holds
the **credentials and does the authentication** for local users; Gexec manages
those entries through Dex's own API **in process** (no gRPC listener) and keeps
only the user record (profile, `active`, groups, tuples, tokens). Connector
users keep their identity upstream and reach Gexec as claims or SCIM records.
The full split, the linking rules and the lifecycle are in the baseline of the
configuration reference (**Users and Dex**).

### 7.4 Replacing Dex

`auth.mode`:

| Mode                 | Behaviour                                                                                                                                                                          |
| -------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `embedded` (default) | Dex inside the process, §7.3                                                                                                                                                       |
| `external`           | No Dex. Providers in `auth.config` (driver `oidc` or `entraid`) point to any OIDC issuer: Keycloak, authentik, Kanidm, Entra ID (native profile), Okta, Google, an external Dex, … |

Providers and Dex connectors are configured inline or in an optional external
file, see the baseline in §18.

A deployment can use both: the embedded Dex for local and service logins, and
additional external providers next to it.

### 7.5 Access tokens

- Created by a signed-in user (UI or API, `/profile/tokens`), shown once, stored
  as a SHA-256 hash in `user_tokens` (kind `access`) with a display prefix. The
  form is `gxt_<kind>_<random><checksum>`: `gxt_pat_` for the personal access
  token of a user, `gxt_sat_` for the token of a service account, 43 characters
  of randomness and a CRC32 checksum so that secret scanners find it and garbage
  is refused before the database is asked.
- Properties: name, expiry, **scope** `read` or `write` (default `write`),
  `last_used_at` (written at most every five minutes), revocable. A token
  without an expiry gets `auth.token.max_lifetime` (default `8760h`), an expiry
  beyond it is refused. Revoking is immediate; revoked and long expired tokens
  are removed by the cleanup job.
- A token is its owner, never more: every request is authorized live with the
  owner as subject (`user:<id>`), so the intersection with the owner's rights
  holds by construction. `read` tokens only call operations that read.
  Deactivating or deleting the owner (also via SCIM or the identity provider
  sync) ends the use of all tokens at once, the owner is checked on every
  request.
- The contract has exactly two security schemes, `Header` (apiKey, `X-API-Key`)
  and `Bearer` (http bearer). Basic authentication is not a scheme: a password
  cannot work with an external identity provider, not even through Dex. Both
  schemes carry either an access token or an OIDC token (id or access token) of
  the configured issuer; the authentication tells them apart by the `gxt_`
  prefix. An access token is looked up by its hash and never counts as a
  session; anything else is verified as an OIDC token (discovery, signature by
  the issuer's keys, `iss`, `aud`, `exp`, `nbf`, algorithm allow-list) and
  counts as a session. Operations that hand out credentials or manage service
  accounts are marked `session: true` in their `x-authz` rule and answer 403 to
  an access token: creating, listing and revoking tokens and the service
  accounts. The id of a token, never the token, is used in logs and traces.
- Headless start for scripts (Terraform, Ansible):
  `gexec-server token create --name <name> [--user <username>] [--scope read|write] [--expires <duration>] [--kind pat]`
  writes a personal access token straight into the database, so neither a
  service account nor the web interface is needed. The owner is the bootstrap
  admin (`admin.username`) unless `--user` names another person, the bootstrap
  admin is created if the server never ran. The lifetime obeys
  `auth.token.max_lifetime` like in the API (`Tokens.Issue`). Only the token is
  printed to stdout, diagnostics go to stderr, so
  `export GEXEC_SERVER_TOKEN=$(gexec-server token create --name terraform)`
  works; `token list` and `token revoke <id>` complete it. It works while the
  server runs.
- Service accounts: users with `kind=service`, created by platform admins
  through `/service-accounts`, active without a password or an identity at a
  provider, so they cannot sign in (a session of one is refused). Their tokens
  are managed through `/service-accounts/{id}/tokens`. They are authorized like
  any user through tuples, an admin attaches them to projects and groups. Owning
  them by a project or group **(planned)**.
- `gexec-client` takes the token from `--server-token` or `GEXEC_SERVER_TOKEN`
  and sends it as a bearer token. Runner tokens are separate.
- Not yet: restricting a token to one project, a rate limit key per token (rate
  limiting is planned, the request context carries the token for it).

### 7.6 SCIM 2.0

- Endpoint `/scim/v2`, enabled with `scim.enabled`, a static bearer secret
  `scim.token` (rotatable; multiple tokens **planned**), served on the main
  listener, **exempt** from user authentication and from the generic rate limit
  but with its own limit.
- Resources: `Users` and `Groups` (create, read, list with filter, replace,
  patch, delete), `ServiceProviderConfig`, `ResourceTypes`, `Schemas`.
- **Pre-provisioning:** SCIM creates the user and group records, group
  membership and `active` state before the first login. Login then matches by
  `externalId`/`(issuer, sub)`.
- **Authorization tuples:** SCIM group membership and, when mapped, project
  roles are written into OpenFGA by the same code path as the API (§8.4) so that
  group-based project access works before anybody logs in.
- Deprovisioning (`active=false` or DELETE) deactivates the user, revokes tokens
  and open sessions, removes membership tuples, and keeps the user row for audit
  references (soft delete).
- Compatible with Entra ID, Okta, authentik and Keycloak provisioning (tested
  against the documented client behaviours: PATCH `Operations`,
  `filter=userName eq`, paging).

---

## 8. Authorization (OpenFGA)

### 8.1 Modes

| `authz.mode`         | Behaviour                                                                                                                                                                     |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `embedded` (default) | OpenFGA runs **in process** as a Go library. The datastore is set by `authz.driver` and friends; empty means the main database (SQLite: its own file `storage/authz.sqlite3`) |
| `external`           | gRPC/HTTP to a separately operated OpenFGA (`authz.api`, `authz.store`, `authz.token`, `authz.tls.*`)                                                                         |

Embedded datastore drivers: `sqlite3`, `postgres`, `mysql`, `mariadb` (MariaDB
needs the patch set of §8.6). By default the embedded datastore uses the **same
driver and server** as the application database (separate database or schema
name where the engine supports it), so a shared deployment needs one database
only. Everything is behind `authz.Checker` **(exists)**; today the code selects
the backend through `authz.driver` and moves to `authz.mode`.

### 8.2 Model

`pkg/authz/model.fga`, schema 1.1, written on start when it differs from the
latest stored model (model writes are not idempotent). The current model has
`user`, `group` and `project`; the target model is:

| Type       | Relations (summary)                                                                                                                                                                                                                                                                                                               |
| ---------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `user`     | subject                                                                                                                                                                                                                                                                                                                           |
| `group`    | `member: [user]`, `owner`/`admin` manage membership                                                                                                                                                                                                                                                                               |
| `platform` | `admin: [user, group#member]`, `can_administer`, `can_manage_runners`, `can_manage_users`                                                                                                                                                                                                                                         |
| `project`  | `owner`, `admin`, `maintainer`, `operator` (may launch), `viewer`; each `[user, group#member]` with implication `owner ⊃ admin ⊃ maintainer ⊃ operator ⊃ viewer`; `platform` for inheritance; computed `can_view`, `can_update`, `can_delete`, `can_manage_access`, `can_execute`, `can_manage_credentials`, `can_reveal_secrets` |
| `runner`   | `project` / `platform`; `can_view`, `can_manage`                                                                                                                                                                                                                                                                                  |
| `template` | `project`; optional `executor`-level restriction: `can_execute` may be narrowed per template (e.g. an operator may run "deploy-staging", not "destroy-prod")                                                                                                                                                                      |
| `state`    | `project`; `can_read_state`, `can_write_state`, `can_unlock`                                                                                                                                                                                                                                                                      |

Every added permission needs a row in the role matrix test (§19.1).

### 8.3 Enforcement

One order, in this sequence: authenticate (401), the `session` rule (403 for an
access token), the read scope of a token (403), refuse a non-admin on a platform
object (403, before anything is loaded), load the records of the path through
the loader (404; a path may name a record by slug or id, relations are asked for
the id through `Identify`), then the relation checks with `also` (404 when
denied, 503 when the backend cannot decide). The rules are validated strictly at
start and all problems are listed: unknown keys, object types and relations the
model does not have, path parameters the path lacks, a security that does not
match `public`, `session` on a public operation. Paths accept the id or the slug
of a record (the username for users and service accounts): a value with the
shape of an ULID is an id first and a slug when no record has it, anything else
is a slug; types without a slug are reachable by id only (executions,
environment secrets and values, template surveys and vaults). The shared
resolver (`authorize_resolve.go`) does this for every type through a lookup and
hands the record id to the relation checks. A user route (`/users/{user_id}`)
only addresses people; a service account id there answers 404, service accounts
are reached through `/service-accounts`. Identifiers of every table are 26
character ULIDs. The router returns an error when the contract cannot be loaded
and the start command exits through `common.Fail`.

- Every OpenAPI operation declares its relation through `x-authz`
  (`{relation, object}` derived from path parameters, or `{public: true}`); a
  test fails when one is missing; the middleware `Authorizer`
  (`pkg/api/v1/authorize.go`) enforces it before the handler runs and loads the
  records of the path into the context (`API.Resources`). Vocabulary:
  `{relation, object: "type:{path_param}", also: [...]}`,
  `{authenticated: true}`, `{authenticated: true, list: <type>}` (the handler
  scopes the list), `{public: true}` with `security: []`, the flag
  `session: true` on operations that hand out credentials (an access token is
  refused there with 403), and `{relation: admin, object: "platform:gexec"}` for
  platform admins. The routes are registered from the generated server
  interface, so the contract is the route table;
  `gexec-server routes [--format table|json]` prints it with the rule of every
  operation. A route without an operation in the contract is refused (fail
  closed).
- Denied access to a resource the caller cannot see answers **404**, a denied
  platform operation **403**. An undecidable check (backend down or failing)
  answers **503** for every rule kind (the relation, each entry of `also` and
  the id scoping of lists), is logged and counted in
  `<namespace>_authz_check_errors_total{relation}` (`list` for the scoping of
  lists), and never lets the request through nor answers as if the result was
  empty.
- `session: true` marks an operation that hands out or manages credentials
  (access tokens and their tokens, the service account operations, refreshing a
  session). It is only valid on operations that need a principal (not `public`).
  The `Authorizer` evaluates it right after authentication and before any
  relation: a request authenticated with an access token (`gxt_`) is refused
  with **403**, whatever its scope and owner, a session of a signed-in user
  passes on to the rule. Reason: a token must never create, extend or list
  tokens, so a leaked token cannot outlive its revocation.
- Lists are scoped by `ListObjects` ids restricted in the store query, not
  filtered after the fact.
- Runners are not subjects of the user model: their token grants the narrow
  runner protocol only.

### 8.4 Tuples are derived data

The database is authoritative for project/runner/template ownership and for
memberships created through the API or SCIM. OpenFGA is derived state:

- Handlers and SCIM write tuples through one service (`authz` package), in the
  same unit of work as the database change, **retrying** on failure.
- `gexec-server authz rebuild` **(planned)** recomputes every tuple from the
  database and the IdP-derived group membership; it is also run once during the
  migration away from the legacy membership tables (§4).
- Group membership from the IdP is refreshed on login (token groups claim) and
  by SCIM; a user's group tuples converge on both.

### 8.5 Bootstrap and platform admins

`admin.subjects` / `admin.emails` list who is `platform#admin` at start (tuples
are written idempotently). Group-based admins use `admin.groups`. There is no
built-in admin password: the bootstrap admin is a local Dex user created from
`admin.*` (`admin.password_policy`, see Users and Dex).

### 8.6 OpenFGA and MariaDB

The embedded OpenFGA uses its own MySQL storage package against MariaDB.
Upstream's migrations fail on MariaDB. Policy:

1. Keep MariaDB failures out of the critical path: embedded OpenFGA on MariaDB
   is **supported only with the patch set**; SQLite and PostgreSQL are the
   reference datastores.
2. Carry the fix as a list of statement replacements in
   `pkg/authz/migrations.go` (`mysqlPatches`). At start the embedded engine
   takes the MySQL migrations that the pinned OpenFGA module embeds, applies the
   list in memory and runs the result with the same tool and version table. No
   fork, no `replace`, no copied SQL. A statement that is not found exactly once
   is an error, so a dependency bump of OpenFGA fails visibly in CI.
3. Send every patch upstream; **drop the patch** as soon as a release contains
   the fix. If patching proves too costly, the fallback is to run the embedded
   datastore on SQLite or PostgreSQL even when the application uses MariaDB. A
   comment next to each patch links the upstream issue/PR.
4. A CI job runs the embedded OpenFGA test suite against PostgreSQL and MariaDB
   (`task be:test:authz DRIVER=…`, §19.1). An external OpenFGA on MariaDB is the
   operator's responsibility.

---

## 9. Job queue and dispatch

### 9.1 What the queue is for

Two layers, deliberately separated:

| Layer           | Holds                                                                                                                                            | Technology                     |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------ |
| **Durability**  | Which executions exist, who owns which lease, retries, output (background jobs: the durable queue, P8)                                           | the database (§5.2), JetStream |
| **Queue / bus** | Wake-ups ("an execution is waiting"), runner assignment messages across replicas, live output fan-out, cancellation requests, cache invalidation | `queue.Broker`                 |

A message that is lost is harmless: the watchdog and periodic scans find the
database row anyway. This is the property that makes the embedded queue safe.
The broker must offer **at-most-once** publish / subscribe with subjects; that
is the whole contract (`pkg/queue/queue.go`).

### 9.2 Drivers

| `queue.driver`       | Where                                                                                              | Use                         |
| -------------------- | -------------------------------------------------------------------------------------------------- | --------------------------- |
| `embedded` (default) | NATS with JetStream inside the process, in-process connection, **no listener**, file store         | single replica, development |
| `nats`               | external NATS cluster with JetStream (`queue.address`, credentials/token, TLS), replicated streams | multiple replicas, HA       |

There is no Redis queue driver: JetStream covers the embedded, the external and
the clustered setup, Redis is only used for rate limiting.

### 9.3 State directory

`queue.embedded.store` defaults to `file`: the embedded JetStream keeps its
streams on the **local filesystem** at `queue.embedded.path` (default
`storage/queue`), never on object storage or an unlocked network share. In the
chart this is the same PersistentVolume as the SQLite file and local uploads.
`memory` is for tests and ephemeral setups. The embedded queue is **refused with
more than one replica** (`server.strict`). Redis and external NATS need no
directory on the application side.

Background jobs (cleanup, mail, tuple writes) use the durable queue of the
baseline (P8): JetStream work-queue streams and a small `outbox` table for
changes that must commit atomically. **Executions are different on purpose:** an
execution is a domain row with status, output and history that users must see,
so the row itself is claimed with a lease and the queue only wakes replicas up.
That keeps run and log volume off the job queue.

### 9.4 Dispatch

- A runner opens a WebSocket (`/api/v1/runner/ws`) to any replica. That replica
  becomes its **home**; it subscribes to the subject `runner.<id>`.
- On a new or re-queued execution any replica publishes
  `execution.wake.<project>`; every replica with an idle matching runner
  attempts the **database claim**; exactly one wins and sends `job.assign`
  through the runner's connection (published to `runner.<id>` if the winner is
  not the home replica).
- Output chunks from the runner go to the home replica, are persisted, then
  published on `execution.<id>.output` for SSE/WebSocket viewers on any replica.
- Periodic scan (default every 30 s) catches missed wake-ups; the watchdog
  re-queues stale leases (§5.2).
- Cancellation: a status change plus a publish on `execution.<id>.cancel`.

### 9.4a Dead letters

A job that cannot be worked is not lost. When a worker fails the last allowed
delivery (`MaxDeliver` 5), or its handler returns `queue.Permanent(err)`, the
original payload is published to `dlq.<queue>` on the second stream `JOBS_DLQ`
and the job is terminated. A job whose process crashed or hung on every delivery
is moved from the advisory of JetStream for the exhausted deliveries, with the
reason "exhausted its delivery attempts without a result". The stream keeps its
entries for `queue.dlq_max_age` (default `720h`, restart) and carries the
headers `Gexec-Queue`, `Gexec-Error` (one line, at most 512 bytes: handlers must
not put secrets into errors), `Gexec-Attempts`, `Gexec-Failed-At`,
`Gexec-Message-Id` and the `traceparent` of the enqueuer.

- Broker: `DeadLetters`, `RetryDead` (a new job with its own id, then the entry
  is removed, so a repeated retry enqueues nothing twice), `DiscardDead`,
  `CountDead`.
- API, platform admins only: `GET /admin/dead-letters`,
  `POST /admin/dead-letters/{sequence}/retry`,
  `DELETE /admin/dead-letters/{sequence}`. Entries show queue, error, attempts,
  `failed_at`, `trace_id` and size, never the payload, which may hold secrets.
- CLI: `gexec-client admin dlq list|retry|discard`; web interface: the "Dead
  letters" page of the administration with Retry and Discard.
- Metrics: `<namespace>_job_dead_letters` (gauge, computed at scrape) and
  `<namespace>_job_dead_letters_total{queue}`.

Runbook. An alert on `<namespace>_job_dead_letters > 0` for 15 minutes, for
example `expr: gexec_server_job_dead_letters > 0` with `for: 15m`, tells that a
job needs a person. Open the "Dead letters" page (or
`gexec-client admin dlq list`), read the error and follow `trace_id` in the
trace backend. Fix the cause, then retry the entry; discard it when the work is
obsolete. Entries older than `queue.dlq_max_age` expire on their own, an alert
should fire well before that.

### 9.5 Scheduler

Cron schedules are triggered by a scheduler loop in the server; with several
replicas exactly one triggers a given fire time through a database unique key on
`(schedule_id, fire_time)` (no leader election needed). The catch-up window
(`scheduler.catchup`) fires missed runs after downtime within the window.

---

## 10. Storage

### 10.1 Database

- Drivers: `sqlite3` (default; pure Go; WAL, single writer), `postgres`,
  `mysql`/`mariadb`.
- Migrations: timestamped Go files in `pkg/migrations`, registered in
  `migrations.go`. With `database.migrate=true` (default) the server applies
  them at start **under a database lock**; with `false` it never writes the
  schema, it waits (about two minutes, logging the number pending) until
  `<binary> database migrate` has applied them and fails naming that command
  when the time is over. The same switch covers the datastore of the embedded
  authorization engine, which `database migrate` prepares together with its
  store and model. `database.migrate=true` with `server.replicas > 1` is a
  configuration error. Migrations must work on all three engines; the test suite
  runs them against each (§19.1).
- All timestamps are stored in UTC.
- A migration that cannot be rolled forward safely is a release-note item.

### 10.2 Files

`upload.driver`:

| Driver           | Backend                                                   | Notes                                                                                                       |
| ---------------- | --------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `file` (default) | directory `upload.path` (`storage/uploads`)               | single replica or a ReadWriteMany volume                                                                    |
| `s3`             | any S3 compatible store: AWS S3, RustFS, MinIO-compatible | multiple replicas; path-style option, region, endpoint, optional presigned URLs / proxying (`upload.proxy`) |

Used for: execution artifacts and large outputs, terraform state documents (§6),
uploaded files, avatars. Objects are addressed by opaque keys, never by
user-supplied paths; the `file` driver refuses path traversal and sets
permissions from `upload.perms`.

### 10.3 Secrets at rest

`encrypt.passphrase` derives the key for credentials, environment secrets,
vaults and state documents (`pkg/secret`). Key rotation **(planned)**: stored
key id per record, a `rotate` command re-encrypts in batches.

---

## 11. API conventions

1. `/api/v1/…`, JSON, defined in `openapi/v1.yaml`; the document is the contract
   and the order of work (§AGENTS "API Development Workflow").
2. Errors are problem objects with a **stable machine code** and a localized
   `message` (§13). Validation errors list fields.
3. Lists: `limit`/`offset` (or cursor), `sort`, `search`; always bounded.
4. Long operations return the resource in a non-final state; clients follow via
   SSE (`/stream`) or poll.
5. **Idempotency:** `Idempotency-Key` header on execution creation.
6. **Rate-limit headers** (§14) and `Retry-After` on 429.
7. **Compatibility:** additive changes within v1; breaking changes get `v2` or a
   deprecation period of at least two minor releases. `oasdiff` runs in CI
   against the last release.
8. Every operation has `x-authz` (§8.3) and a tag; the generated clients (here
   and in the SDK repositories) use `operationId`s that must stay stable.
9. OpenAPI documentation is served at `/api/v1/docs` when `server.docs` is on.

---

## 12. Frontend

- Vue 3 SPA in `frontend/`, built with Vite into `pkg/frontend/files` and
  **embedded** in `gexec-server` (`embed.FS`); `server.frontend` can point to a
  directory to override it without rebuilding. SPA routes fall back to
  `index.html`; assets are cache-busted and served with long cache headers.
- Runtime configuration (`/config.json`): API base, enabled providers, feature
  flags, default locale; the image is the same for every environment.
- Structure: `feature/<name>/{components,providers,store,views}`, generated API
  client in `frontend/client` (never edited by hand), Pinia stores, Reka UI
  components.
- Live execution output through SSE with resume by sequence number.
- Accessibility (keyboard, focus, contrast) and light/dark themes are
  requirements, not extras.
- Frontend code ships with Vitest tests next to it (§19, AGENTS.md).

---

## 13. Internationalisation

Languages: **English (`en`, source) and German (`de`)**. Adding a language means
adding catalog files; no code change.

| Area                      | Mechanism                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Frontend                  | `vue-i18n`, loaded from `frontend/i18n/locales/<lang>.json`; a CI check enforces key parity, sorted keys and matching placeholders; dates, numbers and durations through `Intl`                                                                                                                                                                                                                                                  |
| Stubs today **(partial)** | `frontend/i18n` wires `vue-i18n` with `en` and `de` (`frontend/i18n/locales/<lang>.json`, a vitest checks key parity, sorted keys and placeholders); the locale is the stored choice (`gexec.locale`), then the browser languages, then `en`, since the API carries no user locale yet. Only the dead letters, access token and service account screens and their navigation entries use it, the other screens are still English |
| Backend                   | gettext catalogs `locales/<lang>.po` embedded in the binary; used for API error messages, emails/notifications and the Dex login theme where possible                                                                                                                                                                                                                                                                            |
| Negotiation               | explicit user preference (`users.locale`, from the IdP `locale` claim at first login, editable) → `Accept-Language` → `i18n.default` (`en`)                                                                                                                                                                                                                                                                                      |
| Stability                 | API error **codes**, enum values, audit event types and log messages are **never translated**; only human-facing `message` fields are                                                                                                                                                                                                                                                                                            |
| Storage                   | the database holds neutral data (codes, parameters); text is rendered at read time in the reader's locale                                                                                                                                                                                                                                                                                                                        |

Missing translations fall back to English, never to the key. Translators work on
the catalogs through a translation platform; the repository stays the source of
truth.

**Translating the web interface.** The catalogs are
`frontend/i18n/locales/<lang>.json`, nested vue-i18n messages. `en.json` is
written in the repository with the code; every other language is translated on
[Hosted Weblate][weblate], which commits its changes back. The component there
has the file mask `frontend/i18n/locales/*.json`, the monolingual base file
`frontend/i18n/locales/en.json`, the format "JSON nested structure file" and a
JSON output with sorted keys and an indentation of two spaces, so that its
commits pass the check unchanged. `task fe:i18n:check` (`mise run i18n:check`,
part of `task fe:lint` and so of `task check` and CI) verifies the format, that
no language has a key the source lacks, placeholders, linked messages and plural
forms, that every key code uses exists and every key is used, and that a
translated view has no text left in its template; the views that are not
converted yet are only counted (`--strict` lists them). A language named in
`I18N_REQUIRE` (default `de`) must be complete, any other language may be in
progress and falls back to English text by text. `task fe:i18n:fix` sorts and
formats the files and never changes a text. A new language also needs its entry
in `frontend/i18n/index.ts` today.

**Translating the server.** The texts of the server are gettext catalogs in
`locales/`: `messages.pot` is the template, `<lang>.po` a language, both
embedded in the binary (`pkg/i18n` loads them, negotiates the language and
translates with plural forms). `task be:i18n:extract` scans the code for the
calls of the translator (`T`, `TC`, `N`, `NC` with literal texts) and for the
fixed texts of the API answers (`Message: ToPtr("…")` of a `Notification` in
`pkg/api/v1`, context `api`), writes the template and merges it into every
catalog: a new message is empty, a reworded one keeps its translation marked
fuzzy, a removed one is dropped. The template is deterministic (sorted, file
references without line numbers, no dates), so a stale one is a diff. The tool
is the Go program `hack/i18n`; `task be:i18n:check` (`I18N_REQUIRE=<lang,…>`
names the languages that must be complete) verifies that the template matches
the code and that placeholders and plural forms of the translations are right.
It is part of `task be:lint`, and German has to be complete by default.
**(partial)** The handlers do not translate their answers yet: the catalogs and
the package exist, the request language is not applied.

**Hosted Weblate.** One project with two components. The server: file format
"gettext PO file", file mask `locales/*.po`, template for new translations
`locales/messages.pot`; the template is updated in the repository only
(`task be:i18n:extract`), never by the service. The web interface: as described
above. `.weblate` configures `wlc`, the command line client, for the project.

---

## 14. Rate limiting (optional)

`ratelimit.enabled` (default **false**).

- Token bucket per key; keys: access token id, user id, else client IP (taken
  from `server.trusted_proxies`-aware headers).
- Classes with their own limits: `auth` (login, callback, token exchange; the
  strictest, per IP), `read`, `write`, `upload`, `scim`, `state` (Terraform
  polling is bursty), `execute` (creating executions). **Runner connections and
  health probes are never limited.**
- Drivers (`ratelimit.driver`): `memory` (default, per replica, correct for one
  replica and a sensible upper bound otherwise) and `redis` (shared across
  replicas, atomic script). An unreachable Redis follows `ratelimit.fail`
  (default `open`) and increments a metric.
- Responses: `429` with `Retry-After` and `RateLimit-Limit` / `-Remaining` /
  `-Reset` headers; metric `gexec_ratelimit_rejected_total{class}`.
- Operators who already limit at an ingress or gateway should leave it off.

---

## 15. Observability and operations

- **Logging:** `slog`, JSON by default, pretty for development, request id on
  every line, no secrets.
- **Metrics:** Prometheus on a separate listener (`metrics.addr`, optional
  token), including HTTP, executions by status and executor, queue depth, runner
  count, authz check latency and errors, queue publish errors, state locks. A
  ServiceMonitor is part of the chart.
- **Health:** `/healthz` (process) and `/readyz` (database, authz, queue,
  upload, issuer reachable) on the metrics listener. `/readyz` lists the state
  of each dependency but always answers 200: a short outage of one dependency
  hits every replica at once and must not take the whole application out of the
  Service; `gexec-server health` and `gexec-runner health` for container probes.
- **Tracing** (OpenTelemetry, `pkg/tracing`): one span per HTTP request,
  continued from an incoming `traceparent` and named after the route;
  `tracing.endpoint` (OTLP/HTTP, empty exports nothing) and
  `tracing.sample_ratio` (hot); the trace id is in the access log. Below the
  handler there are spans for database queries (the query with placeholders,
  never the values), authorization calls (relation and object type, no ids), the
  dispatch to a runner, background jobs (the trace of whoever enqueued continues
  in the worker) and, in the runner, the job with its checkout and tool steps
  (the `traceparent` travels in the assignment). The runner exports directly to
  the collector, `tracing.endpoint` of its own configuration, empty by default.
- **Audit:** `events` records who did what to which resource, including logins,
  token creation, state unlock, SCIM changes; append-only, exposed per project
  and globally, retained by the cleanup.
- **Cleanup job:** removes old executions/outputs/events, expired tokens,
  orphaned files; runs in every replica guarded by a database lock.
- **Graceful shutdown:** stop accepting, tell runners to drain, let running
  executions finish up to a timeout or hand them back to `waiting`.

---

## 16. Deployment

### 16.1 Modes

|                | **`standalone` profile (single replica)** | **`ha` profile**                                  |
| -------------- | ----------------------------------------- | ------------------------------------------------- |
| Server         | 1 replica                                 | N replicas behind a load balancer                 |
| Database       | SQLite file on a volume                   | PostgreSQL (or MariaDB/MySQL)                     |
| Authentication | embedded Dex (static or connector)        | embedded Dex on the shared DB, or an external IdP |
| Authorization  | embedded OpenFGA, SQLite                  | embedded on the shared DB, or external OpenFGA    |
| Queue          | embedded NATS                             | external NATS                                     |
| Files          | local directory on a volume               | S3 compatible object store (or RWX volume)        |
| Runners        | on the same host or a few elsewhere       | many, `container`/`kubernetes` sandbox            |
| Volumes needed | one (`storage/`)                          | none for the server                               |

### 16.2 Single binary quick start

`gexec-server server` with only `GEXEC_ENCRYPT_PASSPHRASE` and
`GEXEC_SERVER_HOST` serves the UI, API, Dex, OpenFGA and the queue, with SQLite
and files under `storage/`. This is the documented 5-minute path.

### 16.3 Replica safety (startup validation, `server.strict`)

The server refuses to start, with a clear message, when it is configured for
more than one replica **and** uses a single-node component:

- `database.driver=sqlite3`, embedded OpenFGA on SQLite, Dex storage on SQLite,
- `queue.driver=embedded`,
- `upload.driver=file` on a non-shared volume (warning, cannot be detected).

Because Kubernetes replica count is not visible to the process, the chart sets
`GEXEC_SERVER_REPLICAS` (`server.replicas`) and the check uses it.

### 16.4 Helm chart

`chart/` **(exists, to be extended)**:

- Deployments for `server` and `runner`, services, `HTTPRoute` (Gateway API) and
  optional `Ingress`, `ServiceMonitor`s. There is no cleanup `CronJob`: cleanup
  runs in the built-in worker of the server with a fixed interval, it has no
  settings.
- Secrets (`secrets.<name>`) for token, encrypt passphrase, database, upload,
  SCIM, runner, admin bootstrap, **Dex** (client secret), **OpenFGA/queue**
  credentials and the client secrets of external providers, each either
  generated, given as a value or referenced from an existing secret
  (`existingSecret`). A Secret is mounted read-only at `/etc/secrets/<name>`.
- `values.yaml` switches: `database.*`, `auth.mode`, `authz.mode`,
  `queue.driver`, `upload.driver`, `ratelimit.*`, `scim.*`, `replicas`,
  `persistence.*` (one PVC for `standalone`, none for `ha`).
- Optional subcharts or documented examples for PostgreSQL, NATS, Redis and an
  S3 store are **not** bundled; the chart wires to services the operator
  provides.
- Pod hardening by default: non-root, read-only root filesystem (writable
  `storage/` volume or emptyDir), dropped capabilities, seccomp runtime default;
  runner Deployment documents the extra rights the `kubernetes` sandbox needs (a
  Role to create pods in a dedicated namespace).
- The effective configuration is rendered from `values.config` into a ConfigMap
  per component (`server.yaml` and the providers file for the server,
  `runner.yaml` for the runner), mounted as a **directory** at `/etc/gexec` (no
  `subPath`, so the kubelet updates the files in place) and selected with the
  `--config-file` argument. No setting reaches a process through the
  environment: a secret is a `file:///etc/secrets/<name>/<key>` reference in the
  file, resolved by `config.ResolveSecrets` after loading. Every key is
  classified `hot` (applied without a restart) or `restart`; the chart rolls the
  pods with a `checksum/restart` annotation computed from the files without the
  `hot` keys.
- **Migrations:** for every networked database a `pre-install,pre-upgrade` hook
  job runs `database migrate`. A hook runs before the ConfigMap, the Secrets and
  the ServiceAccount of the release exist on a first install, so the job mounts
  nothing of the release. It is the one pod with environment variables: the
  database and authorization settings come from values, the passwords from the
  Secret the user keeps or from a Secret that is a hook resource itself
  (`<release>-migrate`, weight below the job, created right before it and kept
  until the next run). `mise run chart:valid` checks that no hook references a
  regular object of the release. With the hook the chart renders
  `database.migrate: false` into the server configuration (a computed key), so
  the server waits for the job instead of migrating; without it (SQLite on one
  volume, `migrate.enabled=false` with one replica, or an embedded authorization
  datastore on SQLite, a file in the pod that the job cannot prepare) the
  built-in migrations stay on. More than one replica without the hook job is
  refused at render time. The job also prepares the embedded authorization
  datastore.
- **Template layout** (the same in every chart of the platform): `_helpers.tpl`,
  `_config.tpl` (rendering of the file, the secrets catalogue, checksums,
  mounts), `_project.tpl` (hot keys, extra secret groups, computed settings),
  `server-configmap.yaml`, `secrets.yaml` (one loop over the catalogue),
  `server-deployment.yaml`, `server-service.yaml`, `server-servicemonitor.yaml`,
  `server-pdb.yaml` (ha), `migrate-job.yaml`, `migrate-secret.yaml`, `pvc.yaml`,
  `serviceaccount.yaml`, `httproute.yaml`; Gexec adds `runner-configmap.yaml`,
  `runner-deployment.yaml`, `runner-service.yaml`, `runner-servicemonitor.yaml`
  and `runner-pdb.yaml` (optional, only with
  `runner.podDisruptionBudget.enabled` and more than one replica).
- `chart/ci/standalone-values.yaml`, `chart/ci/ha-values.yaml` and
  `chart/ci/ha-created-values.yaml` are the profiles that `mise run chart:lint`
  and `mise run chart:valid` check.
- A `values.schema.json` generated from the `# -- (type) description` comments
  of `values.yaml` (`mise run schema:values`); Helm refuses an unknown key, a
  wrong type or a value outside an enum.
- `values.config` holds the keys of `config/config.yml` and nothing else (a test
  fails for a key that is not a configuration key). The chart computes
  `server.addr`, `server.replicas`, `metrics.addr`, `log.pretty`, `log.color`
  and `auth.config`; a key that is not set keeps the default of the binary.
- **Secrets in values:** a value that is left empty is generated where the
  application needs one and kept on upgrades; a key name that is set to an empty
  string is not referenced (for an existing Secret that does not hold it).
  Credentials of `config.auth.providers` and `authFile.providers` use file
  references too: `secrets.providers.existingSecret` appears below
  `/etc/secrets/providers/` and a provider says
  `client_secret: file:///etc/secrets/providers/<key>`. `config.auth.providers`
  and `config.auth.dex.connectors` are inline; `authFile` (keys `providers` and
  `connectors`) becomes `auth.yaml`, `auth.config` points at it, its entries are
  appended and names must be unique across both. A rotated Secret rolls the pods
  when its value comes from `values.secrets` or when it is a different Secret
  (both are part of the checksum); generated values never change once the Secret
  exists and a rotated existing Secret is not seen by the chart. Restart keys
  are read once.
- **Runner disruption:** `runner.podDisruptionBudget` (off by default,
  `maxUnavailable: 1`) renders only with `runner.replicas` of two or more, with
  a single replica nothing is rendered instead of a budget that would block
  every drain. A budget cannot protect a running job: once the eviction is
  allowed the pod gets SIGTERM, the runner gives its jobs and its output flush
  `runner.terminationGracePeriodSeconds` (default 30s: 15s for jobs plus 5s to
  flush), then the job is cut off and the lease watchdog of the server requeues
  it. The budget only keeps capacity during node drains.
- The chart refuses combinations the server would refuse (`helm template` fails
  with one message per problem). `config/config.schema.json` (generated from the
  config types) describes the file the chart renders and `values.schema.json`
  (generated from `values.yaml`) is regenerated with `mise run schema`;
  `mise run schema:check` fails when either is stale. `mise run chart:lint` and
  `chart:valid` run for every profile in `ci/*-values.yaml` (`standalone`, `ha`
  with Secrets the user keeps and `ha-created` where the chart makes them):
  lint, render, kubeconform, the hook references, and the proof that bad values
  (a typo, a wrong type, an unknown profile or enum) are refused.
- `chart/README.md` is generated by helm-docs from `chart/README.md.gotmpl` and
  the `# -- (type) description` comments of `values.yaml`
  (`mise run chart:docs`, part of `mise run schema`); `schema:check` fails when
  it is stale. It lists the values and does not explain the chart.
- Smoke-tested in CI with kind in both modes (§19.1).

**Live reload of the config file (`exists`).** `config.Watcher`
(`pkg/config/reload.go`) holds the configuration in effect as an atomic snapshot
(`Current()`). viper's file watcher (it follows the symlink swap of a mounted
ConfigMap) triggers a reload, debounced by one second; a safety poll every
minute resolves the `file://` secrets again, which is how a rotated secret shows
up. A reload re-reads flags, environment and file, resolves secrets, normalizes
and validates, then compares by key:

- an invalid file is **rejected** (logged, the running configuration stays);
- a change of any `restart` key is **rejected** as a whole and its key names are
  logged (never the values), so a rotated database password needs a restart;
- a change of `hot` keys only is **applied**, subscribers get the changed keys.

`gexec_config_reloads_total{result=applied|rejected|unchanged}` counts the
outcomes. The server and the runner start the watcher; the logger applies
`log.*` live. The hot keys are `config.HotKeys()`, the chart lists the same in
`gexec.project.hot` (a test keeps both equal):

| Hot key                                                                               | Applied by                                                                                            |
| ------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| `log.level`, `log.pretty`, `log.color`                                                | the logger, live                                                                                      |
| `i18n.default`, `ratelimit.fail`, `ratelimit.<class>.rate`, `ratelimit.<class>.burst` | their consumers through `Current()` **(planned: rate limiting is not built, nothing reads them yet)** |

Every other key is `restart`; the pods roll through `checksum/restart`.

### 16.5 Container image

Distroless/slim static image per binary, signed with cosign, SBOM attached,
multi-arch (`amd64`, `arm64`). The runner image documents which tools it
bundles; tool images used by sandboxes are separate and configurable.

---

## 17. Local development

`mise.toml` provides tools and **daemons** (via mise's daemon support) so that
`mise daemons start` brings up exactly the services a scenario needs. The
default scenario needs **none**: everything is embedded.

| Daemon                   | Purpose                                                         | Port        |
| ------------------------ | --------------------------------------------------------------- | ----------- |
| `postgres`               | shared database, tests for the `ha` profile                     | 5432        |
| `mariadb`                | MariaDB compatibility (database, embedded OpenFGA, Dex storage) | 3306        |
| `rustfs` + `bucket`      | S3 compatible store; `bucket` creates the bucket after start    | 9100 / 9101 |
| `nats`                   | external queue, JetStream enabled                               | 14220       |
| `redis` (or `valkey`)    | shared rate limiting                                            | 6379        |
| `openfga`                | external authorization mode                                     | 8081 / 8082 |
| `keycloak`               | external OIDC provider, realm imported from `hack/keycloak`     | 8180        |
| `authentik` _(optional)_ | second external OIDC provider                                   | 9000        |
| `mailpit`                | mail capture, once notifications exist                          | 8025 / 1025 |

- Data directories under `storage/<daemon>`, ignored by git.
- Ports and credentials are the defaults in `mise.toml`; per workstation
  overrides in `mise.local.toml` (ignored).
- `hack/daemons.env` exports the matching `GEXEC_*` variables, skipped in CI.
- The daemons are the developer's own. Agents' and teammates' test runs start
  throwaway containers with random loopback ports instead
  (`mise run test:container up|down`, images pinned in `hack/containers.env`,
  kept current by Renovate).
- Checks and generators are mise file tasks under `mise-tasks/`: `schema`
  (`schema:config`, `schema:values`), `schema:check`, `chart:lint`,
  `chart:valid`; the Taskfile calls them (`task schema`, `task check`).
- `hack/compose/` stays for people without mise, with the same scenarios.
- `task watch:server`, `task watch:runner`, `task watch:frontend` run the
  processes with live reload; a seed command creates demo data (`admin.demo`)
  for the UI.

---

## 18. Configuration reference

The full table (key, type, default, flag, env, reload behaviour) is generated
from the config structs (`task docs:config`) **(planned)**. JSON Schemas of the
config files (`config/config.schema.json`, `config/auth.schema.json`) are
generated from the config structs by `hack/jsonschema` and the one of the chart
values from `chart/values.yaml` (`mise run schema`); `mise run schema:check`
fails when one is stale or an example in `config/` does not match its schema,
`config/config.yml` and `config/config.json` are generated from the defaults and
the field comments by `mise run schema` and are never edited by hand (`auth.yml`
and `auth.json` are the hand-written examples of the providers file), every
configuration file carries a reference to its schema
(`# yaml-language-server: $schema=<URL>` in YAML, `$schema` as first key in
JSON, published at `https://dl.gexec.eu/schema/`), and a test fails when a key
is missing in the `config/` examples or in the chart values.

### Shared platform baseline

This service follows the same platform baseline as the other services of its
family: one configuration vocabulary, one set of embedded/external switches and
one set of base decisions. A key with the same name has the same meaning, the
same values and, unless a row says otherwise, the same default. Project specific
sections follow the baseline table.

**Sources and names.** Precedence from low to high: defaults, config file
(`config/config.yml` or `.json`), environment, flags (viper and cobra). The
environment variable of a key is `GEXEC_<SECTION>_<KEY>`, nested keys joined
with `_`. Secret values accept `file://` and `base64://`, are never logged and
never returned by the API. The configuration is validated at start; an invalid
combination names the offending key and stops the process.

| Section     | Keys (default)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `server`    | `addr`, `host` (public URL, also the base of the Dex issuer), `root`, `cert`, `key`, `templates`, `frontend` (override of the embedded UI), `docs`, `trusted_proxies`, `replicas` (`1`, a hint set by the chart), `strict` (`true`: refuse unsafe combinations; `false`: log loudly)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `metrics`   | `addr`, `token`, `pprof`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `tracing`   | `endpoint`, `sample_ratio`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `log`       | `level` (`info`), `pretty`, `color`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `database`  | `driver` (`sqlite3`; `postgres`, `mysql`, `mariadb`), `address`, `port`, `username`, `password`, `name`, `options`, `migrate`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `auth`      | `mode` (`embedded`: Dex in process; `external`: the providers), `providers` (list of external OpenID Connect providers, all active at once, each with a `driver`: `oidc` or `entraid`, `name`, `client_id`, `client_secret`, `endpoints`, `mappings`, `admins`), `config` (optional file with the root keys `providers` and `connectors`, a path, `file:///path` or `base64://content`), `provision` (`allow`; `require-preprovisioned`), `link_by` (ordered list of `sub`, `email`, `username`, `upn`; default `sub,email`, with `auth.mode=embedded` `email`), `token.max_lifetime` (`8760h`, longest lifetime of an access token, restart), `dex.*` (`connectors` (Dex entries `type`, `id`, `name`, `config`), `static_users`, `local_users` (`true`), `development`, `expiry.id_tokens` (`24h`), `expiry.refresh_idle` (`168h`), `expiry.refresh_absolute` (`720h`); the session lifetime of the embedded Dex, ignored with `auth.mode=external`, restart) |
| `authz`     | `mode` (`embedded`; `external`); embedded datastore `driver`, `address`, `port`, `username`, `password`, `name`, `options` (empty: the main database, SQLite gets its own file); external `api`, `store`, `token`, `tls.*`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `queue`     | `driver` (`embedded`; `nats`), `address`, `username`, `password`, `token`, `tls.*`; `dlq_max_age` (`720h`, restart); embedded only: `embedded.path` (`storage/queue`), `embedded.store` (`file`; `file`, `memory`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `upload`    | `driver` (`file`; `s3`), `path` (`storage/uploads`), `perms`, `endpoint`, `bucket`, `region`, `access`, `secret`, `pathstyle`, `proxy`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `ratelimit` | `enabled` (`false`), `driver` (`memory`; `redis`), `address`, `username`, `password`, `fail` (`open`; `closed`), per class `<class>.rate` and `<class>.burst`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `scim`      | `enabled` (`false`), `token`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `encrypt`   | `passphrase` (secrets at rest)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `admin`     | `subjects`, `emails`, `groups` (who is platform admin); bootstrap admin: `create` (`true`), `username` (`admin`), `email`, `password` (secret; empty: random, shown once on stdout), `password_policy` (`initial`; `initial`, `enforce`); `demo`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `i18n`      | `default` (`en`), `locales` (`en`, `de`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |

**Auth providers.** Providers and Dex connectors are configured inline in the
main file (`auth.providers`, `auth.dex.connectors`) or in an optional external
file whose location is `auth.config` (a plain path, `file:///path` or
`base64://content`; YAML or JSON with the root keys `providers:` and/or
`connectors:`, example in `config/auth.yml` and `config/auth.json`). The entries
of the file are appended to the inline ones after loading; names (providers) and
ids (connectors) must be unique across both, a duplicate is a validation error.
`client_id`, `client_secret` and every string in the `config` of a connector
accept `file://` and `base64://` and are resolved after the merge; an
unresolvable reference is an error that names the key, never the value. With
`auth.mode=embedded` upstream logins are Dex connectors (zero are allowed, local
users still work); with `external` at least one provider must exist after the
merge. All three keys need a restart.

**Project sections:** `runner` (`server`, `token`, `ca`, `lease`, `concurrency`,
`tags`; runners honour `HTTPS_PROXY`), `sandbox` (`driver`, `images.*`,
`bubblewrap.*`, `container.*`, `kubernetes.*`), `scheduler` (`enabled`,
`interval`, `catchup`), `state` (`enabled`, `inline_max`, `retain`).

**Rate limit classes** (shared names): `auth`, `read`, `write`, `upload`,
`scim`, `state`, `execute`. Health, metrics and machine-to-machine transports
are never limited.

**Embedded and external.** Embedded components are the default, external
settings take precedence, and every embedded component sits behind an interface
with the same contract test as its external alternative.

| Concern        | Embedded default                                               | External alternatives                                                           |
| -------------- | -------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| Authentication | Dex as a Go library under `/dex`                               | any OIDC issuer (Keycloak, authentik, Kanidm, an external Dex), native Entra ID |
| Authorization  | OpenFGA as a Go library, datastore on the main database        | external OpenFGA                                                                |
| Queue          | NATS inside the process, state on the filesystem if persistent | external NATS                                                                   |
| Database       | SQLite                                                         | PostgreSQL, MySQL, MariaDB                                                      |
| Files          | local filesystem                                               | S3 API (AWS S3, RustFS, MinIO-compatible)                                       |
| Rate limiter   | memory                                                         | Redis                                                                           |

**Topologies.** Two Helm profiles: `standalone` (one replica, everything
embedded, one volume for `storage/`) and `ha` (several replicas, external
database, queue and object storage, authentication and authorization either
external or embedded on the shared database). With `replicas > 1` the server
refuses to start (`server.strict`) on SQLite (application, OpenFGA or Dex
storage) and on the embedded queue.

**Access tokens.** `gxt_<kind>_<random><checksum>`, kinds `pat` and `sat`
(§7.5); only a SHA-256 hash and a display prefix are stored, shown once, scoped,
expiring, revocable. Effective rights are the intersection of the token scopes
and the permissions of the owner. A token cannot create tokens.

**Users and Dex.** Two kinds of user exist, and the line between them is who
holds the credential.

- **Local users** (`auth.dex.local_users`, default `true` with
  `auth.mode=embedded`) use Dex's built-in password connector
  (`enablePasswordDB`). Dex stores the bcrypt hash, renders the login form,
  verifies the password and issues the tokens, so it owns the **credential and
  the authentication**. Gexec never stores a password; it compares one only in
  the self-service change below and leaves all other verification to Dex. It
  manages these entries through Dex's own API implementation **in process** over
  Dex's storage (no gRPC listener): create, update the hash, delete, list. The
  Dex `userID` is the Gexec user id, which keeps the password entry and the user
  record one to one. A password is bcrypt-hashed in the request that carries it
  and is never persisted or logged by Gexec.
- **Connector users** (LDAP, GitHub, OIDC, SAML, …) keep their identity
  upstream. They exist in Gexec only as claims at login or as a SCIM record
  before the first login.

Gexec owns the user **record**: profile, locale, `active`, groups, OpenFGA
tuples and access tokens. The record is created by the first login
(`auth.provision: allow`), by SCIM, or together with a local user, and is
matched by `auth.link_by`. Dex's `sub` is opaque (it encodes connector and
upstream id), so a SCIM `externalId` cannot match it: with embedded Dex the rule
is a verified `email` or the `username`, while a local user links exactly
because Gexec chose the `userID`. With an external issuer `sub` is preferred.

Lifecycle of a local user: an admin creates it with the API, the UI or
`gexec-server user create`; deactivation sets `active=false`, which Gexec
enforces immediately, removes the Dex password entry and revokes the user's
refresh tokens and offline sessions. Dex has no sign-up, no password reset by
e-mail and no disabled flag, so admins reset passwords. **Self-service password
change:** a signed-in local user supplies the old and the new password in the
UI; Gexec compares the old one with the hash of the Dex entry in process, writes
the new bcrypt hash and revokes the user's other sessions. The password exists
in Gexec only for that request and is never stored or logged.
`auth.dex.static_users` remains as a read-only, config-seeded list for
development. Production installs with an upstream directory use a connector
instead. `[VERIFY]` the in-process API of the pinned Dex version and the exact
`sub` encoding of the `local` connector.

**Bootstrap admin.** With `auth.mode=embedded` and `auth.dex.local_users`,
`admin.create` (default `true`) makes sure one local platform admin exists at
every start, from `admin.username`, `admin.email` and `admin.password` (a
secret; `file://` and `base64://` work). Its **identity** (username, e-mail,
`active`, the `platform#admin` tuple) is reconciled on every start, so the flags
stay the source of truth for who the bootstrap admin is. Its **password**
follows `admin.password_policy`:

| `admin.password_policy` | Behaviour                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `initial` (default)     | The password is set only when the Dex entry is created. Later starts never touch the hash, so the admin can change it in the UI. A new admin always gets a password: `admin.password`, or when that is empty a generated one (`pkg/secret`, 24 alphanumeric characters) that is written once to stdout of the process as a marked block, never to the log (`gexec-server token create` writes it to stderr, stdout stays the token). There is **no built-in default password**. |
| `enforce`               | A set `admin.password` is applied on every start (declarative, for GitOps); a change made in the UI is reverted at the next start. An empty `admin.password` changes nothing of an existing admin (nothing to enforce, never regenerated).                                                                                                                                                                                                                                      |

Dex keys password entries by e-mail, so a changed `admin.email` renames the
entry and carries the existing hash over. With `auth.mode=external` or
`auth.dex.local_users=false` the keys `admin.create`, `admin.username`,
`admin.email`, `admin.password` and `admin.password_policy` are ignored with a
log line, and only `admin.subjects`, `admin.emails` and `admin.groups` apply.

**User command.** `gexec-server user` manages local users directly against the
database and Dex storage with the same configuration as the server. It needs
neither a running server nor an API token, so it also serves as the recovery
path after a lockout:

| Command                                              | Effect                                                                                                                                       |
| ---------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `user list`                                          | List users (`--output table                                                                                                                  | json`, `--active`, `--admin`) |
| `user show <id\|username\|email>`                    | Show one user                                                                                                                                |
| `user create`                                        | `--username`, `--email`, `--name`, `--locale`, `--admin`, and the password through `--password-file`, stdin or an interactive prompt         |
| `user update <ref>`                                  | Change profile fields, e-mail or locale                                                                                                      |
| `user delete <ref>`                                  | Delete the record, the Dex entry, the tuples and the tokens                                                                                  |
| `user activate <ref>` / `user deactivate <ref>`      | Toggle `active`; deactivation also revokes sessions                                                                                          |
| `user password <ref>`                                | Set a new password (prompt, `--password-file` or stdin; a password on the command line is refused unless `--insecure-cli-password` is given) |
| `user admin grant <ref>` / `user admin revoke <ref>` | Add or remove the platform-admin tuple                                                                                                       |

The command goes through the same service layer as the API (record, Dex entry
and tuples in one step), so the two cannot drift. It only manages local users;
connector users are managed upstream or by SCIM, and for them only `list`,
`show` and `deactivate` are allowed. Changes are visible to a running server
because the state is in the database, and cached entries are invalidated through
the queue broker where available. `[VERIFY]` SQLite locking when the server is
running (WAL and busy timeout).

**Locales.** The server keeps gettext catalogs in `locales/` (`messages.pot`,
`<lang>.po`), the web interface nested JSON files in `frontend/i18n/locales/`
(`en.json`, `de.json`); English is the source and the fallback. Checks verify
that the template matches the code, key parity and placeholders.

**Local development.** mise daemons (pitchfork) with the shared names:
`postgres`, `mariadb`, `rustfs` plus `bucket`, `nats`, `redis`, `openfga`,
`dex`, `keycloak`, `mailpit`. The default loop needs none of them.

**Base decisions** (shared; change them in every service or in none):

| #   | Decision                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| P1  | No own authentication: no passwords, login forms, MFA or credential sessions. Dex is embedded by default and replaceable by any OIDC provider.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| P2  | `pkg/authn` is kept as a thin OIDC relying party with a native `entraid` driver; Google, GitHub, Gitea and GitLab come from Dex connectors.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| P3  | Dex and OpenFGA are embedded as Go libraries in the same process, never as child processes.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| P4  | Dex owns credentials and authentication: local users live in its built-in password connector (`enablePasswordDB`), connector users upstream. The application owns the user record (profile, state, groups, tuples, tokens), manages Dex's password entries through Dex's API in process, and never stores a credential.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| P5  | SCIM pre-provisions users and groups, linked at first sign-in by `auth.link_by`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| P6  | OpenFGA is derived state with a rebuild command; handlers write tuples through one service.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| P7  | OpenFGA on MariaDB works through patches of upstream's MySQL migrations, applied in memory at start (`pkg/authz/migrations.go`), only for the embedded server and without a fork, dropped when upstream fixes it; fallback is an embedded datastore on SQLite or PostgreSQL.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| P8  | Work is carried by a **durable queue**, not by polling database rows. The queue is NATS JetStream (work-queue streams with ack, redelivery and dead letters) behind one `queue` interface: `embedded` (JetStream in process, no listener, file store at `queue.embedded.path`, default `storage/queue`, on the same volume as SQLite and local uploads), or `nats` (external cluster, replicated streams). A change that must commit atomically with a domain change (tuple writes, deprovisioning) writes a small **outbox** row in the same transaction; a relay publishes it and deletes it. Wake-ups, cancellation, invalidation and live fan-out use the plain broker with at-most-once semantics. Handlers are idempotent, schedules fire once through a unique key, and a periodic reconcile re-derives state so a lost job heals. `queue.embedded.store` is `file` by default; `memory` is for tests and ephemeral setups. The embedded queue is refused with more than one replica. |
| P9  | Files go through `upload` with `file` and `s3`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| P10 | Rate limiting is optional and off by default.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| P11 | English and German in backend and frontend: gettext catalogs in `locales/` for the server, JSON files for the web interface.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| P12 | The OpenAPI document is published per release and language SDKs live in their own repositories. Deviation here: the CLI is part of this repository (§2.1); the sibling services keep it in a dedicated repository.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| P13 | Local services run as mise daemons.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| P14 | The bootstrap admin is a **local Dex user** created from `admin.*` at start. Identity (username, e-mail, platform-admin tuple) is reconciled on every start; the password follows `admin.password_policy`: `initial` (default, set only when the entry is created, never overwritten) or `enforce` (applied on every start). There is no built-in default password. Local users are managed offline with the `user` subcommand of the server binary.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |

Startup validation rejects incoherent combinations (missing secrets, replica
rules from §16.3, Redis rate limit without Redis, `auth.mode=external` without a
provider) with one message per problem.

---

## 19. Testing, CI/CD, conventions

### 19.1 Testing

| Level                | What                                                                                                                                                                  |
| -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Unit                 | Go tests beside the code, `testify`, generated mocks (`mock.go`), in-memory SQLite, fake broker, in-process embedded OpenFGA and NATS, no network                     |
| Authorization matrix | table-driven: every role × every permission against the real model and the in-memory store; negative cross-project tests must yield 404                               |
| Store/migrations     | every migration and store test against SQLite, PostgreSQL **and MariaDB/MySQL** (containers in CI)                                                                    |
| Dex/OpenFGA/MariaDB  | job that runs the embedded Dex and OpenFGA against each database engine; fails when the OpenFGA patch set stops applying (§8.6)                                       |
| Contract             | `oasdiff` against the last release; every operation has `x-authz`; SDK-relevant `operationId`s stay stable                                                            |
| Queue                | one shared test suite run against embedded and external NATS implementations of `Broker`                                                                              |
| Dispatch resilience  | runner outbox, reconnect, watchdog, multi-replica                                                                                                                     |
| Frontend             | Vitest with `happy-dom` and `@vue/test-utils`, co-located `.test.ts`, mocked API client; mandatory for new code                                                       |
| End to end           | a few critical journeys through the real UI and a real runner with the fake sandbox: login via embedded Dex, create project, run a template, see output, read a state |
| Chart                | `helm lint`, `kubeconform`, kind smoke test for the `standalone` and `ha` profiles                                                                                    |

### 19.2 CI/CD

GitHub Actions through mise: lint (`gofmt`, `revive`, `golangci-lint`, `eslint`,
`prettier`), vet, tests (Go, TS), OpenAPI validation and generation drift check
(`task generate` must produce no diff), chart checks, container builds and
signatures, goreleaser binaries, release notes from conventional commits
(commitlint), dependency updates through automated PRs.

### 19.3 Conventions

- Conventional commits, DCO sign-off on every commit, squash merge.
- Every exported Go symbol has a doc comment (`revive`).
- `frontend/client` is generated; never edited.
- No reference to the layout of any other product in code, docs or comments.
- Spec section numbers are stable; code comments may cite `SPEC §x`.

---

## 20. Roadmap and decisions

### 20.1 Work implied by this specification

| #   | Work                                                                                                                                                                       | State                                                                                        |
| --- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| 1   | Remove own password login and admin password; bootstrap admin as a Dex local user (`admin.*`, `admin.password_policy`) or by subject/email; `gexec-server user` subcommand | planned                                                                                      |
| 2   | Embed Dex (`pkg/dex`), mount under `/dex`, SQL storage on the app database, static dev users                                                                               | planned                                                                                      |
| 3   | Shrink `pkg/authn` to OIDC RP + `generic`/`dex`/`entraid` profiles; drop GitHub/GitLab/Gitea/Google OAuth2 paths                                                           | planned                                                                                      |
| 4   | Access token scopes, hashing with prefix, service accounts                                                                                                                 | partial                                                                                      |
| 5   | Extend OpenFGA model (platform, runner, template, state), `x-authz` on every operation, rebuild command; retire legacy membership tables                                   | partial                                                                                      |
| 6   | OpenFGA MariaDB patches applied in memory at start                                                                                                                         | done                                                                                         |
| 7   | Shared broker test suite for embedded and external NATS, startup replica validation                                                                                        | planned                                                                                      |
| 8   | Terraform/OpenTofu HTTP backend with encrypted, versioned, locked state                                                                                                    | planned                                                                                      |
| 9   | Optional rate limiting with memory and Redis stores                                                                                                                        | planned                                                                                      |
| 10  | i18n for frontend and backend, `en` and `de`                                                                                                                               | planned                                                                                      |
| 11  | mise daemons (postgres, mariadb, rustfs, bucket, nats, redis, openfga, dex, keycloak, mailpit) and `hack/daemons.env`                                                      | planned                                                                                      |
| 12  | Chart: Dex, queue, ratelimit, persistence and HA values, schema, kind smoke tests                                                                                          | partial                                                                                      |
| 13  | CLI: OIDC device flow and access tokens instead of password login, import boundary lint, version check; publish the OpenAPI document per release                           | planned                                                                                      |
| 14  | Plan/approve/apply flow for Terraform and OpenTofu                                                                                                                         | planned                                                                                      |
| 15  | OpenTelemetry tracing                                                                                                                                                      | done for HTTP, database, authz, jobs, dispatch and runner; outgoing calls (OIDC, S3) planned |

### 20.2 Decisions

| Date       | Decision                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 2026-12-24 | Gexec does not implement authentication. Dex is embedded by default and replaceable by any OIDC provider.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| 2026-12-24 | `pkg/authn` stays as a thin OIDC relying party with an Entra ID profile; per-provider OAuth2 parsers are removed in favour of Dex connectors.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| 2026-12-24 | OpenFGA is embedded by default (same DB engine as the app, SQLite file for SQLite) and swappable for an external instance; MariaDB works through a patch set applied at build time that is dropped once upstream fixes it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 2026-12-24 | Executions are durable domain rows claimed with a lease; the broker only wakes replicas up.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| 2026-12-25 | Background jobs use a durable queue (JetStream) with a small outbox; embedded JetStream keeps a file store under `storage/queue` on the same volume as SQLite. Bootstrap admin is a local Dex user with `admin.password_policy`; local users are managed with `gexec-server user`.                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| 2026-12-28 | Periodic background work (the cleanup, in gexec also the dispatch watchdog) runs as jobs of `pkg/jobs` on the durable JetStream queue with one enqueue id per period, so several replicas work it once; the commands have no tickers. Tracing (`pkg/tracing`, `tracing.endpoint`, `tracing.sample_ratio`) is part of the baseline. Redis is no queue driver, it stays for rate limiting only. `/readyz` reports each dependency and always answers 200, `<namespace>_dependency_up` exposes them as metrics.                                                                                                                                                                                                                    |
| 2026-12-29 | The OpenFGA patches for MariaDB exist: `DROP INDEX` with a `LOCK` clause becomes `ALTER TABLE … DROP INDEX`, replaced in memory in upstream's embedded MySQL migrations, which the embedded engine then runs itself. The authorization tests run on PostgreSQL and MariaDB.                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| 2026-12-25 | The CLI stays in this repository and is released with server and runner; language SDKs live in their own repositories, generated from the published OpenAPI document.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| 2026-12-25 | Runners are outbound-only (WebSocket over HTTPS), so they work behind NAT and in remote locations; all job traffic and remote state go through the server.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| 2026-12-24 | Rate limiting is optional and off by default.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| 2026-12-24 | Configuration vocabulary and base decisions P1 to P13 (§18) are shared with the sibling services; deviations are listed in the section where they apply.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| 2026-12-25 | Dex owns credentials and authentication for local users through its built-in password connector (`enablePasswordDB`); the application owns the user record and manages Dex's password entries in process (§7.3, §18).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| 2026-12-25 | The chart delivers all configuration as a ConfigMap directory mounted at `/etc/gexec`, secrets as mounted files referenced with `file://`, nothing through the environment. Keys are classified `hot` or `restart`; the process reloads the file with viper's file watcher and applies the hot keys (`config.HotKeys`, §16.4). JSON Schemas of the config files and of the chart values are generated by mise tasks.                                                                                                                                                                                                                                                                                                            |
| 2026-12-25 | The chart has no cleanup CronJob: cleanup is a scheduled job of the queue. A migrate hook job runs `database migrate` for networked databases with its own environment, the server migrates under a lock as well.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| 2026-12-28 | Routing and authorization derive from `openapi/v1.yaml`: every operation carries `x-authz`, the chi routes are registered from the generated server interface and the hand-written route tree and per-route middleware are gone. `gexec-server routes` prints the table. A denied project object answers 404 (before: 403), showing a project needs the `user` relation (before: any authenticated user).                                                                                                                                                                                                                                                                                                                       |
| 2026-12-28 | Jobs that exhaust their deliveries or fail permanently move to a dead letter queue (stream `JOBS_DLQ`, `queue.dlq_max_age`) that platform admins manage through `/admin/dead-letters`, the `gexec-client admin dlq` commands and the web interface (§9.4a).                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| 2026-12-28 | Access tokens are `gxt_pat_` and `gxt_sat_` secrets stored as a SHA-256 hash with scopes `read` and `write`, authorized live as their owner and refused on operations that hand out credentials (`x-authz` `session: true`). Service accounts are users of kind `service` managed by platform admins (§7.5).                                                                                                                                                                                                                                                                                                                                                                                                                    |
| 2026-12-28 | The contract keeps two security schemes, `Header` and `Bearer`, each carrying a session token or a `gxt_` access token; Basic authentication and the separate `Token` scheme are removed (§7.5).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| 2026-12-28 | The ten year token of `/profile/token` and the whoami of `/auth/verify` are gone: personal access tokens replace the first, `/profile/self` the second. `/auth/login`, `/auth/refresh`, `/auth/redirect`, `/auth/providers`, `/auth/{provider}/request` and `/auth/{provider}/callback` stay until the browser login runs through the OIDC relying party only (§7.1).                                                                                                                                                                                                                                                                                                                                                           |
| 2026-12-24 | Languages: English and German, with catalogs for frontend and backend.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| 2026-12-28 | The legacy session JWT login is gone: `/auth/login`, `/auth/refresh`, `/auth/redirect`, `/auth/providers`, `/auth/{provider}/*`, `/auth/verify`, `/profile/token`, the per-provider OAuth2 drivers, `ByCreds`, `gexec-client profile login`, and the keys `auth.session.secret`, `auth.session.expire`, `auth.dex.client.secret` and the provider keys `callback` and `verifier`. `pkg/authn` is a generic OIDC resource server: the credential is an access token or an OIDC token of the issuer; the only route left under `/auth` is the public `GET /auth/config` (issuers, client id, scopes) for the SPA.                                                                                                                 |
| 2026-12-28 | The SPA is a public client `web` with authorization code and PKCE, scopes `openid profile email groups offline_access`. Embedded: issuer `{server.host}{server.root}/dex`, verified in process. External: the `oidc` and `entraid` providers are the issuers; other drivers (`github`, `gitlab`, `gitea`, `google`) are refused there and map to Dex connectors with `auth.mode=embedded`. Admin claims are only granted, never revoked; unverified e-mails never link a user or match an admin rule. A user is found by (issuer, sub), then by `auth.link_by`, else provisioned (`auth.provision`). Embedded Dex stores in memory, in the main database (postgres, mysql) or, with a CGO build only, in `<db>.dex` for SQLite. |
| 2026-12-28 | `gexec-server token create` (also `list`, `revoke`) creates personal access tokens straight in the database for scripting (Terraform, Ansible) without the web interface; it prints only the token on stdout.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| 2026-12-28 | The lifetime of a browser session is the one of the embedded Dex: `auth.dex.expiry.id_tokens` (`24h`) is the validity of an id token, `auth.dex.expiry.refresh_idle` (`168h`, Dex `validIfNotUsedFor`) ends a session that is not used, `auth.dex.expiry.refresh_absolute` (`720h`, Dex `absoluteLifetime`) ends it at the latest, idle must not exceed absolute. With `auth.mode=external` the issuer decides and the keys are ignored. The SPA follows `expires_in` of the issuer and renews through the refresh token; an API answer 401 renews once and retries once, then the user signs in again.                                                                                                                         |
| 2026-12-28 | The embedded Dex always stores in the main database through `pkg/authn/dex/store`, our own implementation of Dex's `storage.Storage` on bun (SQLite, PostgreSQL, MariaDB) on the table `dex_objects`, so no Dex SQL storage, no `mattn/go-sqlite3` and no CGO are involved. The keys `auth.dex.storage.*` and the `<db>.dex` file are gone. Dex's conformance suite must pass against it on all three databases; a Dex update that changes the `Storage` interface fails the build on purpose.                                                                                                                                                                                                                                  |
| 2026-12-28 | The look of the embedded Dex (name, logo, favicon, theme) is fixed by the project and not configurable: the keys `auth.dex.theme.*` are gone. The pages show the product name, the logo and favicon are embedded assets served from the Dex mount under `theme/`.                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| 2026-12-28 | The bootstrap admin respects `admin.password_policy`: a new admin always gets a password, `admin.password` or a generated one (`pkg/secret.Generate(24)`) that is printed once to stdout (stderr for `token create`) and never logged, which deliberately relaxes 'never print a password' for exactly this case; an existing admin changes only with `enforce` and a set `admin.password`. The chart always generates `admin.password` into a Secret; without it read the first start's output (`kubectl logs`).                                                                                                                                                                                                               |
| 2026-12-28 | Authorization has one strict order (authenticate, session, platform refusal, load records, relations by id) and one strict rule validation at start; user routes address people only; migrations create every table in its final shape (no ALTER for branch-introduced columns); dead letters redact credentials in the error text.                                                                                                                                                                                                                                                                                                                                                                                             |
| 2026-12-28 | The migrations at server start are optional: `database.migrate` (default true, restart class). A single node keeps the built-in ones, a chart deployment migrates in the hook job and renders `false`, and with `server.replicas > 1` `true` is refused. With `false` the server waits for the job and never writes the schema.                                                                                                                                                                                                                                                                                                                                                                                                 |

### 20.3 Open questions

- Whether the Dex SQL storage can safely share the application database on every
  engine (table name clashes, MariaDB specifics), or must get its own
  database/schema by default. **Verify with a spike before item 2.**
- Whether state documents should always go through the object store, or live in
  the database below a size threshold (`state.inline_max`) to keep the
  standalone profile simple.
- Whether SCIM needs several tokens (one per IdP) in the first release.
- Whether web sessions should be cookie-only, or issue refresh tokens to the
  browser for long-lived UI sessions.
- Approval flow semantics for `plan` then `apply` (who may approve, expiry of a
  plan, plan storage in the file store).

[agents-md]: AGENTS.md
[asdf]: https://asdf-vm.com/
[dex]: https://dexidp.io/
[weblate]: https://hosted.weblate.org/
