# Security and Privacy (CRITICAL)

Security and privacy are the biggest concern in this project. This rule overrides every other
rule. When a feature and a security or privacy rule conflict, the rule wins, and you tell the human.

## Public repo

The repo is public. Before every commit, check the staged diff for secrets, tokens, private keys,
personal emails, internal hostnames and names of other companies, repos or services. Commits use the
GitHub noreply address. Examples use `example.com`, `example-service`, `Example API`.

## Restrictions

You have NO PERMISSION to access, read, modify, or reference:

- Any `.env` files (`.env`, `.env.local`, `.env.production`, etc.), in this repo or in a scanned folder
- Secrets or sensitive configuration data (API keys, tunnel tokens, signing keys)

Never suggest reading these files for any purpose.

The threat model (`docs/threat-model.md`) lists every trust boundary and what guards it. A change
that crosses a boundary updates it in the same PR.

## Privacy

The user's specs, requests, responses and secrets are theirs. The app and the site learn nothing
about them.

- **No telemetry, no account, no tracking.** The app's only calls on its own are the update check,
  which Settings turns off, and loading the AWS values a trusted `.bika.json` names, through the
  user's `aws` CLI. A new automatic network call needs the human's OK and a Settings switch.
- **Nothing leaves the machine but the request the user sends.** No crash reports, usage counts
  or third-party calls, from Go or the webview.
- **Keep the least on disk.** History is opt-in, open tabs can be turned off, and both mask
  secrets (see Desktop app). A new file the app writes needs the same masking and a switch.
- **The site does not track visitors.** No cookies, analytics, external fonts or scripts. Logs
  hold the method and a capped path, never IPs, user agents, headers or query strings. Rate-limit
  buckets live in memory and are evicted. `Referrer-Policy: no-referrer` stays.
- **No personal data in the repo.** Tests, examples and screenshots use `example.com` and made-up names.

## Desktop app

- **Every read stays in the folder.** Scans, `$ref` targets, `.bika.json` and TLS files go
  through `os.Root`. The scan reads only `*swagger*` / `*openapi*` JSON and YAML files. Remote
  `$ref` is refused.
- **Never follow a symlink for a file the app writes.** `os.Root` stops links that leave the
  folder but follows links inside it, so a repo can point `.bika.json` or its temp file at
  `.git/hooks/pre-commit`. Check with `Lstat`, remove stale temp files, create them with `O_EXCL`.
- **`.bika.json` is untrusted until the user trusts it.** Trust pins the file's sha256; any
  change from outside the app asks again. Shared files never hold a proxy, absolute paths or
  secret values (`guardFileValue` refuses secret-looking names with plain text).
- **Secrets stay in Go memory.** Session values, prompts, AWS values and OAuth2 tokens are never
  logged, written to disk, put in `localStorage` or sent to the webview. Views are masked; reveal
  and copy are explicit clicks. History on disk is opt-in and masks secret-looking values. Open
  tabs on disk (`tabs.json`, on by default, off in Settings) go through the same masking in Go
  (by name; a body its type does not send is masked whole), keep no upload paths or send
  confirmations, and the previous response for Diff stays in memory.
- **Secret guards on every send:** the environment's `hosts` list (also for the OAuth2 token
  URL, which needs one); with no list, only loopback or a host the user confirms on that send; no
  secret over plain http without a confirmation; no redirect with a secret to another host or from
  https to http; loaded secrets are masked and redacted raw and URL-escaped. Do not weaken any of them.
- **The update download trusts nothing it reads.** `DownloadUpdate` fetches only from the update
  site baked into the build, follows redirects only to that site and GitHub hosts, refuses a
  version that is not newer and a name that does not match the tag, checks the SHA-256 from
  `latest.json`, caps the size and saves with `os.Link`, which never overwrites a file.
- **An update installs only on two matching hashes, a release signature and a click.** GitHub's
  own release API (repo baked into the build) must list the same SHA-256 as `latest.json`, so the
  update site alone cannot push code. The release's `SHA256SUMS` must carry a valid ed25519
  signature from the offline release key (`cmd/bikasend/release.pub`), and list the file with that
  hash, so the GitHub account alone cannot push code either. The private key stays encrypted on
  the maintainer's machine; never put it, or its passphrase, in CI or the repo. The user sees the
  hashes and clicks "Update and restart". `InstallUpdate`
  takes no path from the webview: it installs the file `DownloadUpdate` checked, hashes it again,
  unpacks only the expected names through `os.Root` (no links, no paths out, size and file caps)
  and swaps it in with renames. A zip GitHub or the signature does not confirm (no repo, no key,
  no answer, a draft or prerelease, no digest, another hash, no or a bad signature) is deleted: the app saved it, so Gatekeeper and SmartScreen
  would never check it. A confirmed zip the app cannot install (folder not writable) stays saved.
- **Hosts lists change only on an explicit click** ("Always allow" when there is no list, or the
  environment editor). A host outside a non-empty list is refused; the send dialog only offers to
  open the editor, never to send. Show hosts as Go parsed them (`Preview.Host`).
- **Exports are pasted into shells.** `Export` quotes every piece for its language (POSIX single
  quotes, PowerShell single quotes with every curly quote doubled, JSON strings for JavaScript and
  Python), the method included, and turns secrets into `BIKASEND_` environment variables. It
  refuses rather than risks: a secret in any form, control or bidi characters, values HTTPie would
  read as files. curl text fields use `--form-string`, and URLs `--globoff`.
- **Uploads come from the file dialog only.** A spec, cURL import, history entry or restored tab
  never chooses a local file. `addFile` accepts only paths recorded by `PickFile` in this session.
- **The aws CLI is called without a shell.** Every ID, profile and region matches a pattern that
  cannot start with `-`. Never pass user text to `exec` any other way.
- **Untrusted text stays text.** Swagger content and HTTP responses go into the DOM with
  `textContent` or `replaceChildren`, never `innerHTML`, `outerHTML`, `insertAdjacentHTML`,
  `document.write` or `eval`. The webview can call Go, so injected script can read files and send
  requests. A breach of this is a **Blocker** in review.
- **No remote code in the webview.** No CDN scripts, no remote fonts, no iframes. Everything ships
  embedded. The CSP meta tag in `index.html` allows `'self'` only: no inline scripts or styles.
- **Bounded reads.** Responses (`maxBody`), specs (`maxSpec`), all specs in a folder (`maxScan`),
  uploads (`maxUpload`), `.bika.json` (`maxConfig`), `tabs.json` (`maxTabsFile`, `maxTabs`,
  `maxTabFolders`, `maxTabBody`) and aws CLI output are capped. Keep a cap on anything new.
- **Bounded work.** A small hostile file must not cost unbounded memory or time. YAML nesting
  (`maxYAMLDepth`), path keys (`maxPathKey`, no control or format characters), generated
  examples (`maxExampleNodes`, `maxExampleTotal`, also spent by body hints, `maxHints`) and
  response checks (`maxChecks`) have limits. In the webview, the JSON body colours and
  suggestions (`MAX_JSON_TEXT`, `MAX_JSON_TOKENS`) and the response diff (`MAX_DIFF_LINES`,
  `MAX_DIFF_CELLS`) have limits. Every loop over untrusted input must consume input on each pass.
- **The webview never hands Go a URL to open for a secret.** `OpenSecretSource` takes a variable
  name; Go builds the AWS console URL from the stored reference (`SecretConsoleURL`), with a fixed
  host and a region that must match an AWS region pattern.
- **Bound methods are an API.** Every exported method on `api.App` is callable from JS. Add one only
  when the UI needs it, and validate its input in `core`.

## Download site

- Public once the tunnel runs. Treat every request as hostile.
- Downloads resolve only `tag/name` pairs found in the cached release list. A request value never
  becomes a URL or a path by itself.
- The site redirects to GitHub's signed asset URL (`pkg/github.AssetURL`). It does not follow the
  redirect with the token attached and does not proxy file bytes.
- Release names and notes come from GitHub and are untrusted. Render them through `html/template`
  as text, never `template.HTML`. Never `text/template` for HTML.
- `GITHUB_TOKEN` is a fine-grained token, read-only `Contents`, scoped to the bikasend repo only.
  It comes from the environment, never a flag (flags show in `ps`). Never log it; log
  `token_set` as a boolean at most.
- Outbound calls go to the configured GitHub API only, with a timeout and a size cap.
- Every response carries the security headers in `pkg/httpserve/middleware.go` (CSP, nosniff,
  frame deny, no-referrer, HSTS, COOP, CORP, Permissions-Policy), including the router's own 404
  and 405. Do not loosen the CSP: no inline styles or scripts, CSS lives in `static/site.css`.
- Pages, `/downloads/` and `/latest.json` are rate limited per client (`pkg/httpserve/ratelimit.go`).
  The client IP comes from `CF-Connecting-IP` only with `-behind-cloudflare` and only from a
  private peer. That is safe only while the container publishes no ports and is reached through
  the tunnel alone. Never add `ports:` to the compose file.
- Keep the DoS limits in `pkg/httpserve`: server timeouts, the header cap, the in-flight cap and
  capped log paths. Work per request stays O(1) under the limiter's lock.
- `/healthz` is public: it answers a fixed `ok` with `no-store`. It never shows a version or
  config and never calls GitHub. The Docker health check runs `/site -healthcheck` against
  `127.0.0.1`, because the `scratch` image has no curl.
- GitHub is a shared, rate-limited resource: keep the release cache, the failure back-off and the
  signed-URL cache. A visitor's request never triggers more than one GitHub call.
- Download redirects go only to `https` URLs on `github.com` or `*.githubusercontent.com`.
- Absolute URLs (canonical links, link previews, the sitemap) come from `-public-url`, checked by
  `api.ParsePublicURL`, never from the request's `Host` or `X-Forwarded-Host` header.
- Show a SHA-256 for every file so users can check what they run.
- Listens on `127.0.0.1` by default. Only the Docker image listens on `0.0.0.0`.
- The container runs as a non-root user on `scratch`, with a read-only root filesystem, no
  capabilities, `no-new-privileges`, and memory, CPU, process and log limits.
- `.dockerignore` is an allowlist. Add a path only when the site build needs it.
- Base images are pinned by digest; Dependabot bumps them.
- `TUNNEL_TOKEN` and `GITHUB_TOKEN` come from the shell environment. Never commit them, never
  write them to a file in the repo, never log them.

## CI and supply chain

- Pin every GitHub Action to a full commit SHA with the version in a comment. Dependabot bumps them.
- Workflows start with `permissions: {}` and grant the least each job needs.
- Pass `${{ }}` values to `run:` through `env:`, never inline. Tag names are user input.
- `actions/checkout` with `persist-credentials: false`. No shared Go cache in release builds.
- Jobs that run third-party code (tests, `go install`, `wails build`) get read-only tokens. Only
  release-please (`release-please.yml`: the release PR, the tag, the draft, and starting
  `release.yml` on that tag), the release's `create` job (one `gh release create --draft`, skipped
  when the draft exists) and `publish` job can write, and none runs project code. `publish` takes
  exactly one expected file from each build's own artifact, attests and uploads them to the draft.
  `just publish` signs only a tag on `main` whose commit is that version's release commit, so an
  old commit under a new tag (a signed rollback) is refused. `just publish` signs only files that
  `release.yml` attested for that tag's commit, and builds the signer from the tag; review any
  change to `pkg/sign`, `cmd/sign` or the justfile before publishing. Pre-commit hooks are pinned
  to commit SHAs.
- Pin tool versions (`wails@v2.17.1`), never `@latest`, in CI. `just security` is the exception: a
  scanner must be current.
- Dependabot (`.github/dependabot.yml`) watches Go modules, Actions and the Docker base image.
  Merge its security PRs first.

## Logging

- Log method and path. Never headers, query strings, request bodies or response bodies.
- A secret in a log, on disk, or in the repo is a **Blocker** in review.

## Security audits

Run an audit:

- before every PR,
- after every change to `go.mod`, `internal/site`, `pkg/httpserve`, `pkg/github`, `build/`,
  `deploy/`, `.github/`, or the frontend,
- at least once a month, even with no changes (new CVEs appear in old code).

An audit is:

1. `just security` — `govulncheck` (known CVEs in deps and stdlib) and `gosec` (insecure patterns).
   Fix every finding, or record why it does not apply with a `#nosec` comment that names the reason.
2. The `security-auditor` agent (`.agents/agents/security-auditor.md`) over the diff, or over the
   whole repo for the monthly audit.
3. Update Go and Wails when a fix lands: `go get -u github.com/wailsapp/wails/v2 && go mod tidy`,
   and bump `golang:` in `build/site/Dockerfile`.

Report the result to the human: what was checked, what was found, what was fixed.
