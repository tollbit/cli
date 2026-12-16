# Changelog

All notable changes to the TollBit CLI are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.3] - 2026-12-16

### Changed

- The analytics skill (`tollbit guide --skill analytics`) now gives agents
  examples of what the data can answer, from crawler, blocking and referral
  analyses to agent sessions and, with intelligence access, brand reports,
  leads, blocked demand and topics. Agents share them when a user asks
  what's possible, and on broad questions can point out one related thing
  the data shows. It also defines the Intelligence metrics the way the dashboard
  does, and leaves table and column details to `tollbit analytics schema`,
  which drops its out of date rules for the brand traffic table.
- The CLI skill (`tollbit guide --skill cli`) now points agents to the
  analytics skill for questions about their organization's own sites.

## [0.6.2] - 2026-12-14

### Security

- Built with kin-openapi v0.154.0, which fixes known vulnerabilities in
  OpenAPI parsing.

## [0.6.1] - 2026-12-08

### Fixed

- `tollbit functions --property <host>` now says when it finds nothing,
  instead of printing nothing: no functions at the property, or none matching
  the intent, with the command to browse the property's functions.

## [0.6.0] - 2026-12-07

### Added

- Agent functions: APIs that properties offer to agents, paid per call.
  `tollbit functions --property <host>` browses a property's functions, or
  searches them when given an intent. `tollbit connect <property> <function>`
  calls one, minting a TollBit auth token for paid calls; with only a property
  it opens an interactive session.
- `tollbit search` lists related agent functions from any property after the
  content results. `--json` output has a new `functions` key.
- `tollbit dev functions` builds and publishes agent functions: create a
  function, draft and update versions, submit them for automated checks and
  TollBit review, release a verified version, and stake it on properties your
  organization owns. Stakes can be paused, and functions archived.
  `scaffold-info` prints what a function's service needs, including
  `TOLLBIT_AUTH_TOKEN_REDEEM_URL` with `--env`.
- `tollbit guide --skill function-dev` prints, or installs with `--install`, a
  skill for building agent functions. `tollbit doctor` reports it with the
  other bundled skills.
- A prompt for any agent, `prompts/create-agent-function.md`, that guides a
  user from an idea to a live agent function. Each release publishes it at
  `https://tollbit.com/.agents/cli/prompts/create-agent-function.md`.

### Changed

- The `cli` skill covers finding and calling agent functions.

### Removed

- `tollbit guide --skill` no longer accepts `consumer` or an empty value. Use
  `cli`, or leave out `--skill`.

## [0.5.5] - 2026-11-18

### Changed

- Every request the CLI sends now also carries the `X-Tollbit-Access-Method: cli`
  header, which TollBit services use to tell the CLI apart from other TollBit
  clients.

## [0.5.4] - 2026-11-18

### Changed

- The install prompt now opens with a plain "Install the TollBit CLI." in
  place of a bold label, which showed as raw asterisks when pasted.
- The install prompt's Perplexity steps now say that custom connectors need a
  Pro, Max or Enterprise plan, and that on Free connecting fails with "Failed
  to enable connector".
- The install prompt's Perplexity steps now say to choose Sign in on first
  connect for buying content or analytics, and to remove the guest account
  after signing in, because Perplexity keeps it as the default account.
- Every request the CLI sends now identifies it with the `Tollbit-CLI/v<version>`
  User-Agent and the `X-Tollbit-Client` header. Analytics queries and schema
  calls, and release downloads during self-update, sent neither before.

## [0.5.3] - 2026-11-17

### Changed

- The install prompt now walks Gemini Enterprise and Microsoft 365 Copilot
  admins through registering with TollBit using one command and adding TollBit
  as an MCP server, instead of saying TollBit can't connect there yet.
- The install prompt now walks users through adding TollBit as an MCP server
  (a custom connector) in Claude, ChatGPT, Gemini and Perplexity, with each
  product's own guide, in place of "Install: MCP (coming soon)". Gemini
  Enterprise and Microsoft 365 Copilot get an admin hand-off section. The
  Claude plugin install section is removed.
- When an agent that can run commands can't install the TollBit CLI, the
  install prompt now has it connect TollBit as an MCP server instead, with
  steps for Claude Code, Codex, Cursor, Antigravity and GitHub Copilot CLI.
- The install prompt now also covers ChatGPT, the Claude mobile apps, Grok and
  Mistral Vibe as MCP products, and gives admin steps for Microsoft Copilot
  Studio and Slackbot. A product without a shell that isn't listed follows the
  MCP steps if the user can add a custom MCP server there. The MCP fallback
  now also covers any other agent, and a failed `tollbit doctor` check leads
  to it after the troubleshooting report.

## [0.5.2] - 2026-11-16

### Added

- Each GitHub Release now includes `install.sh` and `install.ps1`, listed in
  its checksums file. Its build provenance attestation now covers them and the
  install prompts, so the copies on tollbit.com can be checked against it.
- Each release is now also published to `https://tollbit.com/.agents/cli/`,
  for networks that block GitHub: the archives and checksums under `vX.Y.Z/`,
  `install.sh`, `install.ps1`, the install prompts under `prompts/`, and
  `latest`, a text file with a `version=vX.Y.Z` line.

### Changed

- `tollbit doctor` now suspects a sandbox for connection failures and timeouts
  too, not just DNS failures. When every host fails, or a sandbox says the
  network is off (`CODEX_SANDBOX_NETWORK_DISABLED`), the hint says to allow
  network access or run the command in your own terminal, then gives the
  firewall advice. If one host fails and the others work, the hint is unchanged.
- The install prompt now tells agents that install skills with
  `tollbit guide --install <dir>` to check them with
  `tollbit doctor --skills-dir <dir>` and read the skill lines, since a missing
  or out-of-date skill only warns and doctor still exits 0.
- The install prompt now includes the install troubleshooting steps, instead
  of telling the agent to download them. An install usually fails because the
  network is blocked, which also stopped the agent fetching the steps. The
  separate troubleshooting prompt is still published.
- The install prompt's installer commands now delete the downloaded install
  script when they finish, whether or not the install worked, and still exit
  with the installer's status.
- The install prompt runs `tollbit doctor` only once something has installed;
  when nothing installed, the agent goes straight to the troubleshooting steps.
- The install troubleshooting steps now end with "stop": after the report the
  agent doesn't retry the install or carry on with setup unless the user asks.
  Step 3 says to rerun its host probes, not the install, once a sandbox has
  network access.
- Every install method now downloads from `https://tollbit.com/.agents/cli/`
  first, so installs work on networks that block GitHub but allow
  `tollbit.com`: `install.sh`, `install.ps1`, the npm package and self-update.
  If `tollbit.com` can't be reached, they fall back to GitHub Releases as
  before. A checksum mismatch still fails and never falls back. `--repo`
  (`-Repo`) or `TOLLBIT_NPM_REPO` with any other repository uses only GitHub.
  `--base-url` (`-BaseUrl`) sets where the scripts download from first.
- The README, the install prompt, the update instruction for script installs
  and the Claude plugin's install skill now fetch `install.sh` and
  `install.ps1` from `tollbit.com` instead of `raw.githubusercontent.com`. The
  prompt and the skill pin the version with `--version`.
- `tollbit doctor` now checks each release host: `tollbit.com` and GitHub.
- The install troubleshooting steps probe and report `tollbit.com`, and their
  allowlist advice, like the README's, names `tollbit.com` and `*.tollbit.com`
  instead of the GitHub hosts.

### Fixed

- Two self-updates starting at the same moment can no longer both clear a stale
  update lock and run at once.
- `tollbit doctor` now reports a connection the OS blocks or can't route, such
  as a sandbox refusing it with "operation not permitted", as `connect` with a
  hint. It was `other` with no hint. On Windows the same now applies to a
  refused or reset connection.
- `tollbit auth set` only says it cleared a token when it removed one, so a
  fresh install no longer gets that warning. If the change canceled a login
  that was still waiting on authorization, it says that instead.

## [0.5.1] - 2026-11-05

### Added

- `tollbit doctor --skills-dir <dir>` checks the skills installed in the folder
  you gave `tollbit guide --install`. It reports each bundled skill as matching,
  missing or out of date, with the command to fix it. A problem here is a
  warning and doesn't change doctor's exit code. Without the flag, doctor is
  unchanged. Skills installed through the Claude plugin aren't checked.

### Changed

- Remote authorization now uses a confirmation code. `tollbit auth login`
  prints a link for the user to open; after they click Authorize, the page
  shows an `XXXX-XXXX` code, and the user pastes it back for
  `tollbit auth complete <code>`. Case, hyphens, and spaces in the code don't
  matter, and a typo that isn't a valid code doesn't use up the attempt. A
  valid-looking wrong code ends the authorization, so log in again. This
  replaces reading back three icons as the default remote flow.
- `tollbit doctor` no longer sends you to IT first when a sandbox blocks the
  network. When every host fails DNS, or a sandbox says the network is off
  (`CODEX_SANDBOX_NETWORK_DISABLED`), the hint says to allow network access or
  run the command in your own terminal, then mentions DNS, VPN and IT. If only
  some hosts fail, the hint is unchanged.
- The install prompt now has its own Codex section, for the Codex CLI and the
  Codex app. The agent either makes one permission grant for the install or
  gives you the commands to run in your own terminal, instead of trying
  fallbacks that need the same network access. It also offers a Codex rule that
  lets `tollbit` commands, and nothing else, run outside the sandbox. The rule
  covers every `tollbit` command, including paid ones.

## [0.5.0] - 2026-11-05

### Added

- `tollbit doctor` checks that the CLI can run on this machine: the binary
  and PATH, that it can write its state and credentials directories, and
  that every host it calls resolves, completes TLS and answers, telling DNS
  failures, proxy blocks, TLS interception and timeouts apart. It also lists
  the bundled agent skills and their version, so an agent can tell whether
  its installed SKILL.md is out of date. `--json` prints the report for
  agents and support. Exits `1` when a check fails.
- The README documents installing the Claude plugin in the Claude desktop and
  web app (chat and Cowork), and the organization settings Team and
  Enterprise plans need.
- A `tollbit-install-troubleshoot` skill in the Claude plugin, and the same
  instructions as a copy-paste prompt for any agent
  (`prompts/install-troubleshooting.md`). The agent finds where installing the
  CLI fails (a blocked host, a proxy, write access or PATH without admin, a
  blocked binary) and writes a report for TollBit support.
- An install prompt for any agent (`prompts/install-prompt.md`). The agent
  works out which product it's running in from its own environment, even when
  the user names the wrong one, then follows that platform's install steps or
  says TollBit isn't available there yet. The install gives up on a download
  that hangs and falls back to npm or the GitHub release.
- Each release publishes the install prompts at
  `https://assets.cdn.tollbit.com/cli/prompts/`, as `install-prompt.md` and
  `install-troubleshooting.md`, and attaches them to the GitHub release with
  their checksums.

### Changed

- The Claude plugin's `tollbit-install-claude` skill now names the agent, doesn't
  sign in up front, and tells a user who asked for setup what TollBit offers.
- When a command fails because the network, a proxy, TLS or a directory
  write fails on this machine, the error now ends with a pointer to
  `tollbit doctor`.

## [0.4.3] - 2026-10-30

### Added

- This repo is a Claude plugin marketplace. The `tollbit` plugin ships the
  agent skills that `tollbit guide` prints, plus a skill that installs and
  sets up the CLI in Claude's sandbox (chat and Cowork).
- `tollbit guide --skill analytics` prints (or, with `--install`, installs) a
  new skill for querying your organization's site analytics with
  `tollbit analytics`. `--skill cli` is the default. The Claude plugin ships
  both skills.

### Changed

- When end-user proximity hasn't been set, the CLI now detects it instead of
  always using the local browser login flow. On Linux or other Unix systems
  with no graphical display, such as a cloud sandbox, a container or an SSH
  session, it uses the remote flow. On macOS, Windows, WSL and Linux desktops
  it keeps the local flow. A value saved with `tollbit runtime set` still
  takes precedence.

### Fixed

- The npm package's installer now downloads through the proxy in
  `HTTPS_PROXY` (skipping hosts in `NO_PROXY`), like the CLI itself. A
  download that receives no data for 60 seconds fails with an error naming
  the URL instead of waiting forever. This also applies to npm self-updates.

## [0.4.2] - 2026-10-29

### Changed

- `analytics query` no longer prints `meta.bytes_scanned`.

## [0.4.1] - 2026-10-23

### Security

- Built with Go 1.27.3, which rejects certificate chains through eight
  blocked intermediate CA keys.

## [0.4.0] - 2026-10-20

### Added

- Automatic updates. About once an hour the CLI checks which versions TollBit
  supports. When this version is below the supported minimum, a CLI installed
  with the install script or npm downloads the update, installs it, says so on
  stderr, and runs the command again. Other installs print the update command.
- `TOLLBIT_UPDATE_AUTO_UPDATE=false` turns off the self-install. The CLI still
  warns below the latest version and still stops with exit `1` below the
  minimum. `TOLLBIT_UPDATE_CHECK_INTERVAL` sets how often it checks.
- The README and the agent guide describe automatic updates.

### Changed

- The "new version available" notice prints once per run.
- Permission-required errors show the server's message instead of a
  "Missing capability" line.

## [0.3.9] - 2026-10-08

### Added

- Permission-required errors tell the agent what to do: relay the terms link
  to the end user and re-run after they accept, or contact TollBit.

### Changed

- Added additional tables to `tollbit analytics schema`.

## [0.3.8] - 2026-09-28

### Changed

- Help text, messages and documentation now use the TollBit brand name
  consistently.

## [0.3.7] - 2026-09-28

### Changed

- Documentation and repository housekeeping.

## [0.3.6] - 2026-09-28

### Added

- This changelog. GitHub Release notes now come from it.

### Changed

- This repository is now a read-only mirror of released source: each release is
  published as a single commit and tag. Pull requests and issues are no longer
  accepted; see [CONTRIBUTING.md](CONTRIBUTING.md).

## [0.3.5] - 2026-09-15

### Changed

- `tollbit analytics query --help` now describes the SQL dialect as standard
  SQL (SQL:2011), matching the `dialect` field reported by
  `tollbit analytics schema`.

## [0.3.4] - 2026-09-15

### Added

- `analytics query` output includes a `meta` object (row count, whether the
  result was truncated, bytes scanned, and duration) when the server reports
  it, and warns on stderr when the result was cut off at the server's row
  limit.
- `analytics query` suggests a next step when a query fails because of an
  unknown table, a statement that is not allowed, the scan limit, or a
  timeout.

### Changed

- `analytics schema` now prints a JSON object with `dialect`, `tables`, and
  `limits` instead of a bare array of tables. Tables and columns can include
  descriptions, allowed values, and clustering columns. Update scripts that
  parse the old array.

## [0.3.3] - 2026-09-11

### Changed

- `tollbit analytics` help now explains the SQL dialect, that only a single
  `SELECT` statement is accepted, how daily timestamp buckets work, and how to
  stay within the server's scan and row limits, with working examples.
- `analytics query` reports clearer usage errors for empty SQL or more than
  one argument.

### Removed

- The `--user-agent` flag on `analytics query` and `analytics schema`. It had
  no effect on analytics requests.

## [0.3.2] - 2026-09-11

### Added

- `tollbit analytics schema` lists the analytics tables and columns you can
  query, as JSON.

## [0.3.1] - 2026-09-11

### Changed

- Internal fixes; no user-facing changes.

## [0.3.0] - 2026-09-11

### Added

- `tollbit analytics query <SQL>` runs a SQL query against your
  organization's TollBit analytics and prints the result as JSON. It requires
  authorization on behalf of a user and organization.

### Changed

- `auth status`, `auth login`, and `auth complete` show the email address and
  organization name you are authorized on behalf of, not just their IDs.
  `auth status --json` adds `primary_email` and `organization_name`. If the
  names cannot be looked up, the IDs are shown with a warning.
- `auth status` output is aligned in columns, with the on-behalf-of details on
  separate lines.

## [0.2.5] - 2026-08-06

### Added

- `tollbit feedback "message"` sends feedback about the CLI to TollBit. Add an
  optional `--rating` (1 to 5), `--category`, or repeatable
  `--metadata key=value`, and use `--json` for machine-readable output.

### Changed

- When end-user proximity has not been set, the CLI now uses the local browser
  login flow instead of the remote flow. To keep the remote flow, run
  `tollbit runtime set --end-user-proximity remote`.

## [0.2.4] - 2026-07-30

### Added

- A remote login flow for agents that run somewhere other than the user's
  browser, such as a cloud sandbox. `tollbit auth login` prints a consent URL
  for the user to open; after approving, the user reads back three icons shown
  on the page, and the agent finishes with
  `tollbit auth complete <first> <second> <third>`.
- `tollbit auth complete` finishes a pending authorization. `auth login` and
  `auth complete` exit with code 3 while authorization is still pending, and
  `auth status` shows the pending authorization.
- `tollbit runtime status`, `tollbit runtime set`, and `tollbit runtime help`
  view and save the end-user proximity: `local` when the CLI runs next to the
  user's browser, `remote` when it runs elsewhere. It decides which login flow
  is used. Override it for one run with the global `--end-user-proximity` flag
  or `TOLLBIT_RUNTIME_END_USER_PROXIMITY`. Without a saved setting, the remote
  flow is used.
- `tollbit auth login` prints the end-user proximity and login flow in use.
- `tollbit guide` and the installed skill include login instructions for the
  local and remote flows.

### Fixed

- `tollbit search --programmatic-only` now filters on whether content is ready
  to license, matching the Programmatic label shown in results.

## [0.2.3] - 2026-07-21

### Added

- `tollbit auth logout --force` clears local credentials even when the token
  cannot be revoked on the server.
- Install with `go install github.com/tollbit/cli/cmd/tollbit@latest`. Update
  notices for Go installs show the matching `go install` command.
- Release archives and the npm package include the MIT `LICENSE`. Release
  archives also include third-party license notices.

### Changed

- `tollbit auth logout` no longer removes local credentials when it cannot
  reach the server to revoke the token. It exits with an error and you stay
  logged in; retry when online, or use `--force`.

### Security

- Release binaries always connect to TollBit's official auth and API
  endpoints. Endpoint overrides from environment variables, flags, or config
  files are ignored.
- During login, the CLI only opens `http` and `https` URLs in the browser.

## [0.2.2] - 2026-07-16

### Changed

- The bundled agent skill has a clearer description, so agents use it more
  reliably when asked for news, articles, or sources on a topic. Reinstall it
  with `tollbit guide --install <SKILLS_DIR>`.

## [0.2.1] - 2026-07-15

### Changed

- Next-step hints after `search` and `content pricing` are now written to
  stderr, so stdout contains only results.
- `tollbit guide` and the bundled skill lead with the search, pricing, and
  fetch workflow, and document exit codes, output streams, and non-interactive
  fetch for automation.

### Security

- The CLI no longer loads a `.env` file from the current directory
  automatically. Set `TOLLBIT_ENV_FILE` to load one; only `TOLLBIT_`-prefixed
  variables are read from it.

## [0.2.0] - 2026-07-15

### Added

- `tollbit search "query"` searches content on the TollBit network. Results
  are labeled Programmatic (licensable through the CLI) or Enterprise (contact
  TollBit for access). Supports `--size`, `--next-token`, `--properties`,
  `--programmatic-only`, `--user-agent`, and `--json`.
- `tollbit content pricing <url>[,<url>...]` shows licensing rates for one or
  more article URLs.
- `tollbit content fetch <url>` buys and fetches licensed content. The price
  is shown for confirmation unless you pass `--confirm`; every fetch is
  charged. Use `--toDisk <path>` to save the content, `--rate-index` to pick a
  rate, and `--json` for the full response. A spinner shows progress.
- `tollbit auth` commands for the agent profile and authorization: `login`,
  `logout` (`--all` also clears the profile), `set`, and `status` (`--json`,
  and `--check` for scripts: exit 0 when valid, 1 when invalid or expired, 2
  when missing).
- Commands that need authorization start the browser login automatically.
  Refresh tokens keep you logged in after the access token expires.
- `search` and `content pricing` suggest the next command to run.
- `tollbit guide` prints the agent guide, and
  `tollbit guide --install <SKILLS_DIR>` installs it as an agent skill.
- `tollbit version` and `tollbit --version`.
- Install with the shell script (macOS and Linux), the PowerShell script
  (Windows), npm (`@tollbit/tollbit-cli`), or the archives on GitHub Releases.
- The CLI warns on stderr when a newer version is available and shows the
  update command for how it was installed. Versions that are no longer
  supported get a clear "update required" message.

### Changed

- Earlier versions (0.1.x and before) were released from a previous repository.

[0.3.8]: https://github.com/tollbit/cli/compare/v0.3.7...v0.3.8
[0.3.7]: https://github.com/tollbit/cli/compare/v0.3.6...v0.3.7
[0.3.6]: https://github.com/tollbit/cli/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/tollbit/cli/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/tollbit/cli/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/tollbit/cli/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/tollbit/cli/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/tollbit/cli/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/tollbit/cli/compare/v0.2.5...v0.3.0
[0.2.5]: https://github.com/tollbit/cli/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/tollbit/cli/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/tollbit/cli/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/tollbit/cli/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/tollbit/cli/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/tollbit/cli/releases/tag/v0.2.0
