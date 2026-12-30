# automatio

The command line tool of [Automatio](https://automatio.ai), one AI agent for automation, coding and research. Describe a job in plain words; the agent works on it and brings back the result, in your terminal or in a script.

```console
$ automatio run "In one sentence: what is the newest stable Go version according to go.dev/dl?"
Started task bdca472d-e776-5233-a929-9ad34b495bad
According to go.dev/dl, the newest stable Go version is **Go 1.27.5**.
Done in 15s. 33 credits. Task bdca472d-e776-5233-a929-9ad34b495bad
```

The answer goes to standard output and everything else to standard error, so `automatio run "..." > answer.md` holds the answer alone.

## Install

| | |
| --- | --- |
| Homebrew (macOS, Linux) | `brew install automatio-co/tap/automatio` |
| Scoop (Windows) | `scoop bucket add automatio https://github.com/automatio-co/scoop-bucket` then `scoop install automatio` |
| npm | `npm install -g @automatio-ai/cli` or `npx @automatio-ai/cli` |
| Script (macOS, Linux) | `curl -fsSL https://raw.githubusercontent.com/automatio-co/cli/main/install.sh \| sh` |
| Nix | `nix run github:automatio-co/cli` |
| mise | `mise use -g github:automatio-co/cli` |
| eget | `eget automatio-co/cli --asset tar.gz --file automatio` |
| Docker | `docker run --rm -e AUTOMATIO_API_KEY registry.gitlab.com/automatio-ai/cli:1 search "postgres connection pooling"` |
| asdf | `asdf plugin add automatio https://github.com/automatio-co/asdf-automatio.git` |
| Dev container | the feature [`registry.gitlab.com/automatio-ai/cli/features/automatio:1`](https://github.com/automatio-co/devcontainer-features/tree/main/src/automatio) |
| Go | `go install github.com/automatio-co/cli/cmd/automatio@latest` |
| deb, rpm, apk, Arch package | on the [releases page](https://github.com/automatio-co/cli/releases/latest) |

Every release has checksums and a [build attestation](https://docs.github.com/actions/security-for-github-actions/using-artifact-attestations): `gh attestation verify <file> --repo automatio-co/cli`.

Ready for pipelines: [GitHub Actions](https://github.com/automatio-co/automatio-action), [GitLab](https://gitlab.com/automatio-ai/agent-task), [Azure Pipelines](https://marketplace.visualstudio.com/items?itemName=automatio.automatio-agent-task), [Buildkite](https://github.com/automatio-co/automatio-buildkite-plugin), [Bitrise](https://github.com/automatio-co/bitrise-step-automatio), [Dagger](https://github.com/automatio-co/dagger-automatio), [Tekton](https://github.com/automatio-co/tekton-automatio), and [Woodpecker, Drone and Harness](ci/plugin).

## Sign in

1. Make an API key at [automatio.ai/integrations](https://automatio.ai/integrations?tab=api-keys). For `automatio run` switch on **Agent runs**; **Max credits per job** limits what one task can spend.
2. Run `automatio login` and paste it.

The key goes into the keyring of your computer (macOS Keychain, Windows Credential Manager, Secret Service on Linux). A computer without a keyring gets a file that only you can read. In CI, set `AUTOMATIO_API_KEY` instead; it wins over a saved key.

## Commands

| Command | What it does |
| --- | --- |
| `automatio run "<goal>"` | Gives the agent a task, waits, prints the result |
| `automatio get <task id>` | Gets a task; `--wait` picks up a running one |
| `automatio list` | Lists your newest tasks |
| `automatio search "<words>"` | Searches the web, 1 credit |
| `automatio read <url>` | Reads a web page as Markdown, 1 credit |
| `automatio screenshot <url> -o page.png` | Takes a picture of a web page, 2 credits |
| `automatio me` | Shows what your key may do and what it has spent |
| `automatio login`, `logout` | Keeps or removes your key |

`--json` prints the answer of the API, `--quiet` prints the result and errors only. `automatio <command> --help` shows the rest.

### Longer tasks

A task runs at Automatio, not on your computer. When you press Ctrl+C or the time is up (`--timeout`, 30 minutes by default), the task goes on, and the program prints the command that picks it up:

```sh
automatio get <task id> --wait
```

Start a task without waiting, and go on from an earlier one:

```sh
id=$(automatio run --no-wait "Compare five uptime monitors")
automatio get "$id" --wait --output report.md
automatio run --continue "$id" "Now as a table with prices"
```

Hand it a text (a task holds 25,000 characters in all):

```sh
git log --oneline v1.0..HEAD | automatio run --file - "Write release notes from these commits"
```

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | done |
| 1 | the task failed, or the call was refused |
| 2 | wrong use of a command or flag |
| 3 | the agent asks something and waits; answer at automatio.ai |
| 4 | the task still runs |
| 130 | stopped with Ctrl+C; the task goes on |

### Shell completion

Homebrew and the Linux packages install it. Otherwise: `automatio completion --help`.

## Good to know

- The answers are written by an AI and can be wrong or incomplete. Do not let one decide alone on something you cannot undo.
- Control characters are removed from every answer, because its text can come from web pages.
- The program sends your goal and your key to `automatio.ai`. Screenshots are loaded from the link the API returns, without the key. It collects no usage data. [Privacy policy](https://automatio.ai/privacy)
- An account is free to start with 1,000 credits, no card. [Prices](https://automatio.ai/pricing)

For CI there are also a [GitHub Action](https://github.com/automatio-co/automatio-action) and a [GitLab component](https://gitlab.com/automatio-ai/agent-task).

## Help

[Open an issue](https://github.com/automatio-co/cli/issues) or write to support@automatio.ai. API documentation: [automatio.ai/api-docs](https://automatio.ai/api-docs).

MIT license.
