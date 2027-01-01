# Changelog

Notable changes to `cyall`, newest first. Each release adds a section headed `## [x.y.z] - YYYY-MM-DD`; the release workflow checks that the top section matches the version it ships.

## [0.3.0] - 2027-01-01

- `cyall init` sets up a repository: it writes a `.cyall.toml` with your server and project, and adds a part to `AGENTS.md` that tells coding agents how to read `CYALL:` tags.
- `cyall get` takes a `cyall://<id>` tag, or a link to an entry such as `https://cyall.dev/<id>`. Both need a ContextY'all server 1.5.0 or later.
- `.cyall.toml` can name the repository's server with `host`, and `cyall` uses the profile you saved for it. `cyall` 0.2.0 and earlier refuse a file with `host`, so wait until everyone who works in the repository has updated.
- `CYALL_KEY` isn't sent to a server that only a `.cyall.toml` names, unless it would go there anyway. Set `CYALL_HOST` to the same address to use it there.
- `cyall login` suggests the repository's server, and asks whether you trust it if you have never logged in to it.
- **Changed:** with no server set anywhere, `cyall` uses `https://contextyall.dev` instead of stopping.
- **Changed:** `cyall status` with nothing set up checks that server. It still exits 4 when the server answers, but 6 when it can't be reached, and `--json` prints the server's state instead of an error.
- A guide to linking code to entries: https://docs.contextyall.dev/links

## [0.2.0] - 2026-12-31

- `cyall waitlist` joins the ContextY'all beta waitlist. It doesn't need an account or an API key.
- `cyall upsert` adds one item to an entry that holds a JSON array, or updates the item that matches it. It needs a ContextY'all server 1.3.0 or later.
- `cyall get --id` reads an entry by its public ID. `ls` shows the ID, and `--json` and `--meta` include it. These need a ContextY'all server 1.5.0 or later.
- **Changed:** `put` and `rm` refuse an empty `--if-match` with exit code 2 and change nothing. Before, they ignored it and skipped the version check.
- `cyall login` asks again, up to three times, when the pasted key is empty or isn't a valid key.
- An API key given as a server address is refused before any request, and error messages and `--verbose` logs hide keys given in the wrong place.
- A reference site: https://docs.contextyall.dev/

## [0.1.0] - 2026-12-23

- First release of `cyall`, the command-line client for the ContextY'all `/v1` API.
- `get`, `put`, `edit`, `rm` and `ls` for entries, with ETag-based conflict checks on `put` and `edit`.
- `login`, `logout`, `profile` and `status`; keys live in the OS credential store, or `CYALL_KEY` on machines without one.
- Per-repository `.cyall.toml` to pick a profile or project.
- Stable exit codes and `--json` output for scripts and agents.
- Install with Homebrew (`brew install drewapicture/tap/cyall`), the install script, a release archive or `go install`.
