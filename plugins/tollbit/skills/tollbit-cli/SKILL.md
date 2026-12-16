---
name: tollbit-cli
version: 0.6.3
description: Search for news and articles and ground answers in licensed publisher content on the TollBit network, and discover and call agent functions at publisher properties. Use whenever the user wants to find news, articles, reporting, or sources on a topic or current event — searches the catalog, then prices and fetches full article content (paid) with the tollbit CLI — or wants to browse or invoke a TollBit agent function at a property with `tollbit connect` (paid per call). For the organization's own site analytics, it points to the tollbit-analytics skill.
---

# TollBit CLI

Primary workflow: `search` → `content pricing` → `content fetch`. Authentication is triggered automatically by the CLI when needed.

Agent functions at a publisher property: `connect <property> help` (or `search "<intent>"` when the property is unknown) → `connect <property> <function> --help` → `connect <property> <function> <operation>` (paid per call; see [Agent functions](#agent-functions-connect)).

```bash
tollbit search "climate policy" --size 10
tollbit content pricing https://example.com/article-1,https://example.com/article-2
tollbit content pricing https://example.com/article --json
tollbit content fetch https://example.com/article --confirm --toDisk ./article.md
```

## Search

```bash
tollbit search "climate policy" --size 10
tollbit search "query" --json
tollbit search "query" --programmatic-only
tollbit search "query" --next-token "…"
```

Results are labeled **Programmatic** (licensable via the CLI now) or **Enterprise** (reach out to TollBit for access). Use `--programmatic-only` to limit results to Programmatic content. Without it, search spans the full catalog of discoverable content on the network. Only Programmatic results can be priced and fetched via the CLI.

When more results exist, human output prints a `--next-token` value (or `nextToken` in `--json`); pass it back to continue.

After the content results, search may list **Related agent functions** from any property: name, function slug, property and description, plus a `tollbit connect <property> <function> --help` hint. Follow the hint to see the function's operations and per-call prices (see [Agent functions](#agent-functions-connect)). In `--json`, they are under `functions`; each item carries `property` and `functionSlug`.

Human (non-`--json`) search and pricing write a next-step command hint to stderr (pricing after search, fetch after pricing).

## Fetch (paid)

**Every fetch charges money.** Pricing is shown and you must confirm unless you pass `--confirm` (automation still incurs cost).

```bash
# Interactive: shows price, prompts to confirm, then a stderr "Fetching" spinner until the body prints to stdout
tollbit content fetch https://example.com/article

# Non-interactive automation (still paid)
tollbit content fetch https://example.com/article --confirm --user-agent MyAgent-User

# Multi-rate / --json: pick a rate explicitly
tollbit content fetch https://example.com/article --confirm --json --rate-index 1

# Save content to disk
tollbit content fetch https://example.com/article --confirm --toDisk ./article.md
```

Use `--toDisk=<path>` to persist fetched content locally. With `--json`, the full API response is written to stdout (and to disk when `--toDisk` is set).

When no user agent is configured, the org default `-tbcli-` agent is used. Set one with `auth set --user-agent` or pass `--user-agent` on fetch. If the user agent is not registered, the CLI prints the API error and registration guidance (no interactive picker).

## Agent functions (`connect`)

Agent functions are services staked on a publisher property (a hostname such as `example.com`) that agents can discover and call through TollBit.

**Invocations are metered.** Each operation call mints a TollBit auth token and bills according to the function's per-call price.

1. **Check the price before invoking:** `tollbit connect <property> <function> --help` shows each operation and its per-call cost.
2. **Do not repeat the same paid call** to peek at the response shape. Redirect the first response to a file and re-read it locally.
3. **`search`, `connect <property> help`, `functions`, function and operation `--help`, `skill`, and `auth status` are free.** Only operation calls cost money.

Don't know the property? Start with `tollbit search "<intent>"`: its **Related agent functions** section lists matching functions across properties, each with the `tollbit connect <property> <function> --help` command for step 3. Know the property? Start at step 1.

```bash
# 0. Find functions across properties
tollbit search "convert html to markdown"

# 1. See the launch preview and cached discoveries
tollbit connect example.com help

# 2. Browse more functions (up to 50), or search by intent
tollbit connect example.com functions
tollbit connect example.com functions "convert html to markdown"
# or, outside connect:
tollbit functions "convert html" --property example.com

# 3. Inspect a function (operations, per-call price, flags)
tollbit connect example.com markdowner --help
tollbit connect example.com markdowner convert --help

# 4. Read the function's own skill (if needed)
tollbit connect example.com markdowner skill

# 5. Invoke an operation (paid)
tollbit connect example.com markdowner convert --url=https://example.com
```

- Operation flags come from the function's OpenAPI contract and use the `--flag=value` form. `--body-file=<path>` (or `--body-file=-` for stdin) sends a JSON body instead of body field flags.
- The provider's raw response body is written to stdout. A non-2xx provider response is still printed, then the command exits `1`. Missing required operation flags are listed on stderr with the operation help, exit `1`.
- `tollbit connect` owns the global `--help` flag. After the property hostname, use `<function> --help` or `functions help` for scoped help.
- `--user-agent` overrides the agent profile's user agent for one call. On `connect` it goes before the property: `tollbit connect --user-agent MyAgent-User example.com help`. To switch agents, use `tollbit auth set`.
- `connect` is also available as `tollbit c`.

**Agents should prefer the non-interactive forms above.** Humans may use the REPL:

```bash
tollbit connect example.com
# prompt: tollbit (example.com) >
```

Inside the REPL, omit the `tollbit connect example.com` prefix (`help`, `functions "query"`, `<function> …`); `exit`, `quit` or Ctrl-D leaves it.

Building your own agent functions? Run `tollbit guide --skill function-dev`.

Querying your organization's site analytics (bot and agent traffic, referrals, or brands and topics with intelligence)? Run `tollbit guide --skill analytics`.

## Auth (optional)

Auth runs automatically when a command needs a token. To manage the profile explicitly:

```bash
tollbit auth login --name my-agent --user-agent MyAgent-User
tollbit auth status
tollbit auth set --name my-agent --user-agent MyAgent-User
```

End-user proximity describes where the agent environment running the CLI is located relative to the end user's browser. The CLI uses that context to present either the local or the detached (remote) authorization flow. Follow the flow the CLI presents.

Configured local flow: local browser

- For local authorization, run `tollbit auth login` in the same environment as the end user's browser. The CLI opens the browser when configured to do so, waits for the loopback callback, and completes authorization automatically.
- No detached completion command is used for the local browser flow; if authorization is interrupted, rerun `tollbit auth login`.

Configured remote flow: detached code authorization

- For remote authorization, run `tollbit auth login` and relay only the printed consent URL to the end user. After they sign in and click Authorize, the page shows a confirmation code in the form XXXX-XXXX. Ask them to paste it back to you.
- Run `tollbit auth complete <code>` with the code the end user pasted back. Case, hyphens, and spaces do not matter. A wrong code ends the authorization, so use the code exactly as given. The code is a secret: do not repeat it to the end user or save it anywhere.

Remote troubleshooting:
- `malformed confirmation code`: the code is not in the XXXX-XXXX format and no attempt was consumed; confirm the code with the end user, then rerun `tollbit auth complete <code>`.
- `authorization denied`: the code was wrong and the challenge is dead; restart with `tollbit auth login`.
- `authorization still pending`: the end user has not clicked Authorize yet; wait for the end user to finish, then rerun `tollbit auth complete <code>`.
- `authorization expired or invalid`: the challenge can no longer be completed; restart with `tollbit auth login`.

If `auth login` or `auth complete` reports that authorization is still pending, it exits with code 3 and keeps the pending authorization. Wait for the end user to finish and run `auth complete` again (`auth complete` takes: pending auth plus the confirmation code). After authorization succeeds, retry the command that required user/org authorization. Use `tollbit runtime status` to inspect the current setting. When the agent environment is known, prefer `tollbit runtime set --end-user-proximity local|remote` so future commands use the right flow automatically. Use `--end-user-proximity local|remote` only for a one-off override.

## For automation

- Prefer `--json` for machine-readable output on `search`, `content pricing`, `content fetch`, `feedback`, and `auth status`.
- **Exit codes:** `0` success · `1` runtime error · `2` usage error · `3` authorization pending (`auth login` / `auth complete` in a detached flow). `auth status --check` → `0` valid · `1` invalid/expired · `2` missing. Before paid `fetch`, prefer `auth status --check` (or `auth status --json`) so you fail fast instead of hanging on interactive consent.
- **Streams:** stdout carries data only; prompts, spinners, next-step hints, and errors go to stderr. Parse stdout for success data; treat non-zero exit as failure and read stderr when diagnosing.
- **Updates:** the CLI may update itself, print a notice on stderr, and run the command again. stdout and the exit code are the command's own; there is nothing to do. `TOLLBIT_UPDATE_AUTO_UPDATE=false` stops the self-install only: the CLI still warns on stderr when a newer version exists, and still exits `1` with the update command below the supported minimum.
- **Non-interactive fetch:** never call `content fetch` without `--confirm`. Pass `--rate-index N` when multiple rates exist (required with `--json` in that case). Every fetch still charges.
- **Licensable results:** only **Programmatic** results can be priced and fetched; use `--programmatic-only` or skip Enterprise hits.
- **Pagination:** reuse the `--next-token` / `nextToken` from the previous search response when more results exist.
- **Related agent functions:** `search --json` puts them under `functions`. Hand off with `tollbit connect <property> <functionSlug> --help`.
- **Feedback:** use `tollbit feedback "…"` (optional `--rating`, `--category`, `--metadata key=value`) when the user wants to report CLI or product issues to TollBit.
- **Agent functions:** `connect`, `functions` and `dev functions` print human-readable output only; an operation call writes the provider's raw response to stdout. Check the per-call price with `<function> --help` before invoking, and never repeat a paid call to inspect its output.

## Agent function failure modes

| Symptom | Likely cause | Fix |
|---|---|---|
| Empty `functions` results | Narrow intent or wrong property | Browse with `tollbit connect <property> functions` without an intent; confirm the property hostname |
| `unknown function "…" at property …` | Function not staked at that property, or a typo | `tollbit connect <property> help` or `functions "<intent>"` |
| `operation requires user or organization authorization; run tollbit auth login` (or an authorization-required error on a paid call) | The call needs user/org authorization, and automatic authorization is off (`auth.retry_on_obo_required: false`) or not supported by the current auth flow | Run `tollbit auth login`, complete it, then retry the command |
| `401` / `403` on invoke | Missing linked authorization or insufficient scope | `tollbit auth login` when user/org context is required |
| `provider returned <status>` | The function's own service rejected or failed the call | Read the response body on stdout; check the operation `--help` |

Install this skill: `tollbit guide --install <SKILLS_DIR>`.
Compare frontmatter `version` with `tollbit version` when updating.

Auth instructions rendered for local=redirect, remote=code_authorization; re-run `tollbit guide --install <SKILLS_DIR>` if the CLI's auth configuration changes.
