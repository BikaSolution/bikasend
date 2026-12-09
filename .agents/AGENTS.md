# Bikasend

> **For AI agents**: Read this file first, then **always consult `.agents/rules/` before writing or modifying any code**. The rules are the authoritative source for how this codebase must be written.

Bikasend is a stripped-down Bruno/Postman: a cross-platform desktop app (Go + Wails v2) that opens a
folder (for example a repo of Go services), finds the Swagger/OpenAPI files in it, lists
their operations, and sends an HTTP request for the one you pick. A small download site, exposed
through a Cloudflare tunnel, lists the GitHub releases and hands out the builds.

Bikasend is free and open source (MIT, see `LICENSE`), made by BikaSolutions. The repo layout is
`cmd/`, `internal/<svc>/{api,core}`, `pkg/sdk/<svc>`, `pkg/`, `build/<svc>`, `deploy/<svc>`.

**Out of scope**: scripting, injectable JS, test suites, collections, environments, sync, accounts.
Say no to these unless the human asks for them.

## Security and Privacy First (CRITICAL)

**Security and privacy are the biggest concern in this project.** They come before features,
speed and convenience. This app sends credentials to internal APIs, and the site hands out
executables to users. A mistake in either is a breach. When in doubt, choose the option that
keeps data safer and smaller.

- **Think about security on every change.** Before you write code, ask: what input is untrusted
  here, what secret passes through, what can an attacker reach? Write the answer in the PR.
- **Run a security audit often**: before every PR, after every dependency change, after any change
  to `internal/site`, `pkg/httpserve`, `deploy/` or `build/`, and at least once a month. Use the
  `security-auditor` agent (`.agents/agents/security-auditor.md`) and `just security`.
- **Fix or escalate.** A security finding is never "later". Fix it in the same change, or stop and
  tell the human.
- **Protect the user's data.** The app works offline, with no account and no telemetry. The site
  keeps no cookies and logs no IPs. Keep both true (`10-security.md`, "Privacy").
- The full rules are in `10-security.md`. They override every other rule.

## Non-negotiables

1. **Security and privacy first.** See above and `10-security.md`.
2. **Keep the layout.** Mirror the existing structure and idiom (`00-repo.md`).
3. **Minimal dependencies.** Wails is the only third-party Go module. Everything else is stdlib. No npm, no frontend framework, no CDN. A new dependency needs the human's OK (`00-repo.md`).
4. **Go does the work, the frontend renders.** Scan, parse and HTTP live in `core`. The webview calls Go through the Wails bindings (`20-frontend.md`).
5. **Minimal comments.** If a developer can work it out from the name and code, write no comment (`70-comments.md`).
6. **Tests and test data live in `*_test.go`.** Stdlib `testing` only. No `testdata/` or fixture files (`50-testing.md`).
7. **The website tells the truth.** After a feature, upgrade or release change, audit the download site's text against the code (`90-website-audit.md`).
8. **Never exhaust the machine.** Every parser of untrusted input caps size, nesting depth and total work. Heavy commands run with caps (see Agents below).
9. **Nothing private goes public.** The repo is public: no secrets, tokens, personal emails, internal hostnames, or names of other companies, repos or services.

## Quick Reference

| Action | Command |
| --- | --- |
| Run the app (built, like an install) | `just run` |
| Run the app (dev, live reload) | `just dev` (browser view at <http://localhost:34115>) |
| Test | `just test` |
| Vet / lint / architecture rules | `just vet` · `just lint` · `just arch_lint` |
| Fuzz the spec parsers | `just fuzz` |
| Security scan | `just security` (latest govulncheck + gosec) |
| Build app (this OS) | `just app` → `build/bikasend/bin/` |
| Release | Merge the release PR (`just release` shows it), then `just publish vX.Y.Z` (see Releases) |
| Run download site | `just site` (<http://localhost:8091>; set `GITHUB_TOKEN` for a private repo) |
| Quick public URL | `just tunnel` (needs `cloudflared`) |
| Site + named tunnel | `TUNNEL_TOKEN=… GITHUB_TOKEN=… docker compose -f deploy/site/docker-compose.yml up -d --build` |

## Setup

```sh
brew install go golangci-lint just
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
wails doctor                 # checks the platform webview deps
pip install pre-commit && pre-commit install
brew install awscli          # optional: AWS secrets, SSM parameters, SigV4
brew install cloudflared     # only on the machine that hosts the site
```

Platform webviews: macOS uses WebKit (built in). Windows uses WebView2 (built into Windows 11).
Linux needs `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` (build with `-tags webkit2_41`).

## Layout

```tree
cmd/
  bikasend/main.go, wails.json   # Desktop app wiring; version and update URL come from -ldflags
  site/main.go                   # Download site wiring: flags, server, shutdown
internal/
  bikasend/
    api/handlers.go              # App: every exported method is a JS-callable API (thin)
    api/routes.go                # Wails options: window, assets, bindings
    core/service.go              # State: folder, trust, environments, variables, settings
    core/variables.go            # .bika.json model, {{variable}} resolution, secret guards
    core/http.go                 # Build + send requests: auth, TLS, cookies, timing, redaction, AWS
    core/swagger.go, yaml.go     # Scan + parse Swagger 2.0 / OpenAPI 3 (JSON, YAML), $ref, examples
    core/validate.go             # Check responses against the spec
    core/history.go, curl.go     # History (masked on disk), update check, cURL import/export
    frontend/dist/               # index.html, app.css, app.js, Open Sans; embedded
    port.go, types.go, errors.go # Symlinks to pkg/sdk/bikasend/
  site/
    api/handlers.go, routes.go   # /, /changelog, /docs, /feed.xml, /latest.json, /downloads/{tag}/{name}, /healthz
    api/templates/               # layout.html, index.html, changelog.html, docs.html (html/template)
    api/static/                  # site.css, icons, Open Sans, mascot
    core/service.go              # Cached GitHub releases (5 min), release notes, asset lookup
    port.go, types.go, errors.go # Symlinks to pkg/sdk/site/
pkg/
  sdk/bikasend/, sdk/site/       # Contracts: port.go (Service), types.go, errors.go
  awscli/                        # Runs the user's aws CLI: secrets, SSM, credentials, SSO login
  sigv4/                         # AWS Signature V4 signing, stdlib only
  github/                        # GitHub Releases client: list releases, signed asset URL
  httpserve/                     # Stdlib router + rate limiter
build/                           # App icon and Wails platform files; site Dockerfile
deploy/site/docker-compose.yml   # site + cloudflared (pinned by digest)
docs/threat-model.md             # Assets, trust boundaries, threats and mitigations
.github/workflows/               # ci.yml (every PR), release-please.yml (release PR), release.yml (tags), audit.yml (monthly), retry-macos.yml
release-please-config.json, .release-please-manifest.json  # Version rules; the last released version
.golangci.yaml, .go-arch-lint.yml, .pre-commit-config.yaml
```

## Releases

release-please picks the version from the commit titles since the last release (PR titles,
because PRs are squash-merged). Write titles as Conventional Commits so it matches these rules:

- **A new feature** (anything the user can see or do that they could not before): `feat:`, a
  minor bump, patch to 0. `v0.1.11` → `v0.2.0`.
- **Only fixes or upgrades** that ship in the app: `fix:`, `perf:`, `deps:` (Dependabot's Go
  modules) or `build:`, a patch bump. `v0.2.0` → `v0.2.1`. `docs:`, `ci:`, `test:`, `refactor:`
  and `chore:` (Actions and site image bumps) never cut a release on their own.
- **A breaking change**, one that changes how the system works for people already using it:
  major bump, minor and patch to 0. Examples: a `.bika.json` or settings format old files no
  longer load in, a new way of working such as the `aws` CLI integration, a new required tool
  or account, dropping a platform, or removing a feature people rely on. Mark it `feat!:` or with
  a `BREAKING CHANGE:` footer. Ask the human before a major bump: they merge the release PR.

1. `release-please.yml` runs on every push to `main` and keeps one open release PR: the version
   in `.release-please-manifest.json` and `productVersion` in `wails.json`, and `CHANGELOG.md`.
   GitHub starts no workflow for a PR that Actions opens, so CI runs on `main` after the merge.
   Before you merge it, audit the site's text against the code (`90-website-audit.md`). Merging
   it tags the release (`force-tag-creation`), creates a **draft** with the changelog, and
   starts `release.yml` on the tag (a tag pushed with the Actions token starts nothing itself).
2. `release.yml` keeps that draft (or creates one for a tag pushed by hand), builds on native
   macOS, Windows and Linux runners (read-only token) with the version, the site URL (repository
   variable `SITE_URL`), the repo and the release public key baked in, then a separate job attests
   and uploads `Bikasend-<tag>-<platform>.zip` plus `Bikasend-<tag>-modules.txt`. When GitHub
   assigns no macOS runner, `retry-macos.yml` reruns that job, at most 3 times.
3. **The human** runs `just publish v0.2.0` from a clean checkout of the tag (`main` right after
   the release PR merges): it checks that the tag's commit is on `main` and is the release commit
   for that version (the manifest and `wails.json` say it, and it changes only the release files),
   lists the commits since the last release, waits for the build,
   checks that the draft holds exactly the expected
   files, that `release.yml` built each from the tag's commit (`gh attestation verify`) and
   GitHub's digests, builds the signer from the tag (any change to it since the last release is
   shown in full and must be confirmed), signs `Bikasend-<tag>-SHA256SUMS` with the
   offline release key (passphrase asked; the key never leaves their machine), uploads it with its
   `.sig`, and publishes the draft. Agents cannot do this step: it needs the passphrase. The app
   installs only releases whose signed list holds the file's SHA-256 (`checkSignature`).
   `just keygen` made the key once; `cmd/bikasend/release.pub` holds its public half. Never
   change that file casually: installed apps would refuse every update signed with a new key.
4. The site lists the newest 10 releases (drafts hidden) and refreshes every 5 minutes. GitHub
   provides the SHA-256 of every asset; the site shows it. The app asks `/latest.json` for updates.
5. A download goes `/downloads/<tag>/<file>` → GitHub's short-lived signed URL. The site never
   streams files and never exposes its token.

Edit release notes on GitHub; the site renders headings, bullets and paragraphs, and shows
only the text of a link.

Before you merge the release PR, audit the site's static text against the code (`90-website-audit.md`).

`cmd/bikasend/release.pub` must hold the public key before the first release PR merges: a build
without it fails, and the tag stays.

## How it works

1. **Open** scans the folder through `os.Root` and parses every `*swagger*` / `*openapi*` JSON or
   YAML file (a YAML file with a JSON twin is skipped). It reads `.bika.json` but ignores it
   until the user trusts that exact content.
2. **Variables** come from four scopes, narrowest first: session (memory) → environment →
   folder (`.bika.json`, shared through git) → global (the user's `globals.json`). The spec
   server fills `{{baseUrl}}` last. Secrets are references (`aws`, `ssm`, `env`, `prompt`), never
   values in files.
3. **Send** resolves every `{{variable}}` in Go, applies the guards (allowed hosts, no secrets over
   plain http, no cross-host redirects with secrets), adds OAuth2 or SigV4 auth, sends, then
   redacts secrets from the response and checks it against the spec.
4. The webview only renders. It never holds secret values unless the user clicks reveal.

## Rules — Read Before Writing Code

| Rule | When to apply |
| --- | --- |
| `00-repo.md` | Any change — layout, dependencies, layer boundaries |
| `10-security.md` | **Always** — secrets, untrusted input, the download site, audits |
| `20-frontend.md` | Editing `internal/bikasend/frontend/` or `internal/site/api/templates/` |
| `30-errors.md` | Defining or returning errors |
| `50-testing.md` | Writing or updating tests |
| `60-go-style.md` | All Go code — naming, data passing |
| `70-comments.md` | Writing any comment — keep them rare and short |
| `80-code-review.md` | Reviewing a change — how findings are graded |
| `90-website-audit.md` | After a feature, upgrade or release change — keep the download site's claims true |

## Agentic Coding Structure

`.agents/` is the single source of truth: `rules/`, `skills/` (`create-pr`), `agents/` (`convention-reviewer`,
`security-auditor`).

| Symlink | Points to |
| --- | --- |
| `AGENTS.md`, `CLAUDE.md`, `GEMINI.md` | `.agents/AGENTS.md` |
| `.claude/rules`, `.claude/skills`, `.claude/agents` | `../.agents/rules`, `../.agents/skills`, `../.agents/agents` |
| `internal/<svc>/port.go`, `types.go`, `errors.go` | `../../pkg/sdk/<svc>/…` |

Edit the target, never the link. Keep them symlinks: a copy drifts. If a copy or checkout turns
them into plain files, check they match their target, then restore the links. On Windows, clone with
`git config core.symlinks true` (needs Developer Mode).

### Subagents

- Subagents are allowed. Run **at most two at a time**, and only for independent work.
- A subagent gets the same rules. `convention-reviewer` and `security-auditor` spawn none.
- Do not run the same work yourself while a subagent does it.

### Machine safety

The developer's machine runs their editor too. A runaway command can take it down.

- Never run `go test -fuzz` with default parallelism: Go starts one worker per CPU. Use
  `just fuzz` (2 workers, heap target, a 3 GB cgroup on Linux) or copy its flags.
- On Linux, run long or heavy commands (fuzz, `wails build`, scanners, a new parser on big input)
  in their own cgroup, so an overflow kills only that command:
  `systemd-run --user --scope -q -p MemoryMax=4G -p MemorySwapMax=0 <command>`.
- Ask the human before you run anything that can use more than 4 GB or run for more than 10 minutes.
- If a command is killed (exit 137 or 143), stop. Find the cause in the code before you run it again.
