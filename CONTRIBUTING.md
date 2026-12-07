# Contributing

The TollBit CLI is open source under the [MIT license](LICENSE), but it is
developed privately. This repository is a read-only mirror of each release:
every release is published here as a single commit and a matching `vX.Y.Z` tag,
so you can read and build the exact source of any version.

**We don't accept pull requests or issues here.** Pull requests are closed
automatically. For questions or problems, contact TollBit through
[tollbit.com](https://tollbit.com).

The rest of this file covers building and working on the CLI from source.

## Development

**CI:** `go test ./...` runs on pull requests and on pushes to `main` via [`.github/workflows/ci.yml`](.github/workflows/ci.yml) (Go version from [`go.mod`](go.mod)).

`tollbit guide` prints the embedded skills in [`skill/`](skill/): `--skill cli` (the default) is [`skill/tollbit-cli/SKILL.md`](skill/tollbit-cli/SKILL.md), `--skill analytics` is [`skill/tollbit-analytics/SKILL.md`](skill/tollbit-analytics/SKILL.md) and `--skill function-dev` is [`skill/tollbit-agent-function-dev/SKILL.md`](skill/tollbit-agent-function-dev/SKILL.md). Edit those files only. They are Go templates: `version: {{ .Version }}` takes the CLI version, so a bump never edits them. A new skill works under its directory name with no code change, and `tollbit doctor` and the `guide` help list it. Give it a description in `shortOptions` (`skill/guide.go`), which a test requires, and a short `--skill` value there if you want one.

The Claude plugin marketplace is [`.claude-plugin/marketplace.json`](.claude-plugin/marketplace.json); the plugin lives in [`plugins/tollbit/`](plugins/tollbit/). `make plugin` (`cmd/gen-plugin`, running `internal/generator/plugin`; neither is part of the `tollbit` binary) generates its skills from every `skill/*/SKILL.md`, each exactly as `tollbit guide` prints it; don't edit those by hand. `plugin.json` and `skills/tollbit-install-claude/` (which exists only in the plugin, for Claude's sandbox) are written by hand, except that `make plugin` sets the CLI version in each: `plugin.json`'s `version` and the release tag the install skill fetches `install.sh` from. `skills/tollbit-install-troubleshoot/` is generated from the install troubleshooting prompt's template, [`prompts/install-troubleshooting.template.md`](prompts/install-troubleshooting.template.md).

The prompts agents are given live in [`prompts/`](prompts/). `make prompts` (`cmd/gen-prompts`, running `internal/generator/prompts`) generates [`prompts/install-prompt.md`](prompts/install-prompt.md) from [`prompts/install-prompt.template.md`](prompts/install-prompt.template.md) and [`platforms/supported-platforms.yaml`](platforms/supported-platforms.yaml), [`prompts/install-troubleshooting.md`](prompts/install-troubleshooting.md) from [`prompts/install-troubleshooting.template.md`](prompts/install-troubleshooting.template.md), and [`prompts/create-agent-function.md`](prompts/create-agent-function.md), which walks a user through creating an agent function, from [`prompts/create-agent-function.template.md`](prompts/create-agent-function.template.md). The install prompt also embeds the troubleshooting steps as its last section, so an agent whose install fails doesn't have to fetch them; a change to the troubleshooting template changes both prompts. Every prompt is generated from a `prompts/*.template.md`, which names the release as `{{version}}`; edit the template, never the generated file. `make generate` runs `make prompts`, then `make plugin`. All of these are committed. A test fails when they are stale. Each release uploads every generated prompt to `https://assets.cdn.tollbit.com/cli/prompts/`, and attaches them to the GitHub release, listed in its checksums.

The repo includes a small `Makefile`:

| Target | What it runs |
|--------|----------------|
| `make test` | `go run gotest.tools/gotestsum@latest` (runs `go test ./...` with readable output) |
| `node --test npm/install.test.js` | Tests the npm package's installer (proxy, `NO_PROXY`, time limit); CI runs it too |
| `make build` | `go build -o tollbit ./cmd/tollbit` (binary at `./tollbit` in the repo root) |
| `make alias` | Prints a one-line `alias` so you can point `tollbit` at that binary |
| `make dev-install` | Builds and installs the repo binary into your `tollbit` command path, moving any existing installed binary to `tollbit-original` |
| `make dev-uninstall` | Restores `tollbit-original` back to `tollbit` and removes the dev-installed binary |
| `make bump VERSION=…` | Bumps `internal/version` and install examples in [README.md](README.md), then runs `make generate` |
| `make plugin` | Regenerates the plugin's skills from `skill/*/SKILL.md` and `prompts/install-troubleshooting.template.md`, and its `plugin.json` version from `internal/version` |
| `make prompts` | Regenerates the prompts in `prompts/`: each from its `prompts/*.template.md`, with the install prompt's hints table from `platforms/supported-platforms.yaml` |
| `make generate` | Runs `make prompts`, then `make plugin` |

```bash
make test
make build
./tollbit --help
```

Swap your built binary into your installed `tollbit` command, then restore it later:

```bash
make dev-install
tollbit --version

make dev-uninstall
tollbit --version
```

`make` runs in a subprocess, so it cannot define an alias in your current shell by itself. After `make build`, run:

```bash
eval "$(make alias)"
```

That defines `tollbit` for the rest of the session (for example: `tollbit --help`).

### Local configuration

For local development, point `TOLLBIT_ENV_FILE` at a dotenv file to load it at startup — for example `export TOLLBIT_ENV_FILE=.env` in your shell or direnv (a relative path resolves against the current directory). A `.env` is **not** auto-discovered from the working directory, so a stray `.env` in an unrelated repo can never take effect. Only `TOLLBIT_`-prefixed keys are honored, and existing shell variables are not overwritten. Useful vars include `TOLLBIT_AUTH_BASE_URL`, `TOLLBIT_GATEWAY_BASE_URL`, `TOLLBIT_AGENT_DEFAULT_NAME`, `TOLLBIT_CREDENTIALS_STORAGE_DIR`, and `TOLLBIT_LOG_LEVEL`.

Before each command the CLI checks the version policy at `<foundry.base_url>/cli/v1/version-policy` and caches it in `update-check.json` in the runtime state dir. It warns on stderr when a newer version exists and stops below the supported minimum. `update.check_enabled` turns the check on; it is set in the config files only and cannot be overridden. `tb-cli.config.development.yaml` turns it off, so set it to `true` there to try the check locally. `update.check_interval` (`TOLLBIT_UPDATE_CHECK_INTERVAL`, e.g. `1h`) sets how often it refreshes. The env var works in release builds. `foundry.base_url` (`TOLLBIT_FOUNDRY_BASE_URL`) can be overridden in dev builds only.

When the check finds the CLI below the minimum, a build installed by `scripts/install.sh` updates itself when `update.auto_update` is on (`TOLLBIT_UPDATE_AUTO_UPDATE`, works in release builds): it downloads the release archive and checksums from `<base>/v<version>/` for the first base in `update.release_base_urls` that serves them (`https://tollbit.com/.agents/cli`, then GitHub Releases; a checksum mismatch does not move on to the next), verifies the SHA-256, replaces the binary and runs the command again. A global npm install updates through npm instead: `npm install -g @tollbit/tollbit-cli@<version>`, with npm's output on stderr, then the command runs again. It prints the instruction and exits 1 instead when `npm` is not on `PATH`, the binary is not under `<npm prefix -g>/lib/node_modules/@tollbit/tollbit-cli` (a project `node_modules`, `npx`, pnpm, Yarn or Volta), that folder or `<prefix>/bin` is not writable, on Windows (npm cannot replace the running binary), or when `npm install` fails. A gateway `426 cli_update_required` response does not update or re-run the command: the command fails with the update instruction, and the versions from the response are saved to `update-check.json` so the next command's check updates. `update.release_base_urls` (`TOLLBIT_UPDATE_RELEASE_BASE_URLS`, comma-separated) can be overridden in dev builds only. `tb-cli.config.development.yaml` turns `auto_update` off so a dev build never replaces itself; preview and `go install` builds, and binaries in a directory the user cannot write, print the update instruction and exit 1 instead.
