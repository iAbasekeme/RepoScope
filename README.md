# RepoScope

A terminal tool for GitHub repository insights. It uses the public GitHub REST API to show a repository's popularity, metadata, and issue activity, and can compare repositories side by side.

```
$ reposcope compare gin-gonic/gin labstack/echo gofiber/fiber
               gin-gonic/gin   labstack/echo   gofiber/fiber
Stars          89,829          32,926          41,180
Forks          8,889           2,489           2,199
Watchers       1,409           520             336
Open issues*   869             75              17
Language       Go              Go              Go
License        MIT             MIT             MIT
Created        2014-06-17      2015-03-01      2020-01-16
Last push      4 days ago      3 days ago      19 minutes ago
Archived       no              no              no

* open issues include pull requests
```

## Install

Requires Go 1.26+.

```sh
go install github.com/iAbasekeme/RepoScope/cmd/reposcope@latest
# or, from a clone:
make build          # -> ./bin/reposcope
```

## Usage

| Command | Description |
|---|---|
| `reposcope repo <owner/name>` | Description, stars, forks, watchers, language, license, topics, dates, size |
| `reposcope issues <owner/name> [-n 10]` | Exact open-issue count (PRs excluded) and the most recent open issues |
| `reposcope compare <repo> <repo> [...]` | Compare 2–10 repositories side by side, with the leader in each metric highlighted |
| `reposcope rate-limit` | Show your remaining API quota and when it resets (this check uses no quota) |
| `reposcope ui [owner/name...]` | Launch the interactive terminal UI (Overview, Issues, Compare tabs + live quota bar) |

Repositories can be given as `owner/name`, `github.com/owner/name`, or a full URL such as `https://github.com/owner/name/issues`.

### Interactive UI

Launch a full-screen terminal UI with `reposcope ui`:

```sh
reposcope ui                                  # start with an empty search prompt
reposcope ui iAbasekeme/RepoScope             # open directly on Overview
reposcope ui gin-gonic/gin labstack/echo      # open directly in Compare
```

Keybindings:

- `/` or `i` — focus the repository input bar (`Enter` submits, `Esc` cancels)
- `1`, `2`, `3` or `Tab` — switch between **Overview**, **Issues**, and **Compare**
- `j` / `k` or `↑` / `↓` — scroll open issues
- `c` — add the current repository to Compare
- `h` / `l` or `←` / `→` — select a repository in Compare; `d` removes it, `x` clears all
- `r` — refresh the active tab and API quota
- `q` or `Ctrl+C` — quit

### Global flags

| Flag | Description |
|---|---|
| `--json` | Machine-readable output |
| `--token` | GitHub token (default: `$GITHUB_TOKEN` or `$GH_TOKEN`) |
| `--timeout` | Per-request timeout (default `10s`) |
| `--no-color` | Disable colors (`$NO_COLOR` is also honored) |

### Authentication and rate limits

Without a token, GitHub allows **60 requests per hour**. With any personal access token (no scopes needed for public data), the limit is **5,000 per hour**.

```sh
export GITHUB_TOKEN=ghp_xxx
```

When a limit is reached, RepoScope says which limit was hit and when it resets:

```
error: GitHub API rate limit reached (60 requests/hour). Resets at 19:42 (in 23m).
Tip: set GITHUB_TOKEN (or pass --token) to raise the limit to 5,000 requests/hour.
```

It also prints a warning on stderr when less than 10% of your quota is left.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Generic error, or some repositories in a `compare` failed |
| 2 | Invalid usage or invalid repository name |
| 3 | Repository not found (or private) |
| 4 | Authentication failed or access forbidden |
| 5 | Rate limit reached |
| 6 | Network error, timeout, or GitHub server error |

## Development

```sh
make test    # unit + CLI tests against a fake GitHub server (no network)
make lint    # go vet + gofmt check
make smoke   # runs real commands against api.github.com (uses quota)
```

Project layout:

```
cmd/reposcope/      entrypoint
internal/cli/       Cobra commands, error → message/exit-code mapping
internal/github/    REST client, typed errors, rate-limit parsing
internal/insights/  shared data-gathering logic for CLI and UI
internal/repoid/    owner/name parsing and validation
internal/render/    tables, colors, formatting, JSON
internal/tui/       interactive terminal UI (Bubble Tea + Lip Gloss)
```
