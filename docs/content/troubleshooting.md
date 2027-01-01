# Troubleshooting

Run [`cyall status`](status.md) first. It shows which settings are in use, whether the server is up, and whether your key works.

## Nothing shows when I paste my key

That's expected. `cyall login` hides the key as you paste it. Press Enter afterwards, and `cyall` tells you whether it worked.

## "that doesn't look like a ContextY'all API key"

What `cyall` received doesn't start with `cyall_`, or is missing part of the key. Copy the whole key again.

If you piped the key in with `--key-stdin`, the command before the pipe printed something else. Run `cyall login` on its own and paste the key when it asks.

## "no key came in on stdin"

The command or clipboard you piped from was empty. Run `cyall login` on its own and paste the key when it asks.

## "the API key was rejected"

The key is mistyped, or it was revoked on the server. `cyall status` shows where the key came from:

- **`from credential store`:** run `cyall login --profile <name>` with the profile it shows, and paste a new key.
- **`from CYALL_KEY`:** put a new key in that variable.

## "not logged in" or "no API key"

There's no saved key for the profile in use. Run `cyall login`, or `cyall login --profile <name>` if the message names a profile. You can also set `CYALL_HOST`, `CYALL_PROJECT` and `CYALL_KEY`.

If the message says a saved key is only sent to its own server, `--host`, `CYALL_HOST` or a `.cyall.toml` points somewhere other than the profile's server. Remove it, log in to that server, or set `CYALL_HOST` and `CYALL_KEY` for it.

If it says no key is saved for the server this repository uses, run `cyall login` there. Check the address first: it comes from the repository's `.cyall.toml`.

If it says `CYALL_KEY` isn't sent, only the `.cyall.toml` names your server. Set `CYALL_HOST` to the same address.

## "No server is set, so cyall used https://contextyall.dev"

Nothing named a server, and the hosted one doesn't know your key or your entry. If you use another server, set `CYALL_HOST`, or add its address to the repository with [`cyall init`](init.md).

## "couldn't save the key"

This machine has no credential store that `cyall` can use, which is common in containers, over SSH and on CI runners. [Use environment variables](api-key.md#machines-with-no-credential-store) instead.

## An entry I expect isn't found

A key works for one project only. Run `cyall profile show` to check that you're using the right one. A `.cyall.toml` in the repository may be choosing it.

## Command not found

The folder that holds `cyall` isn't on your `PATH`. After the install script, that's often `~/.local/bin`. Add it to your shell's startup file:

```bash
export PATH="$HOME/.local/bin:$PATH"
```

With `go install`, the folder is `$(go env GOPATH)/bin`.

## See the requests

`-v` logs each request and response to stderr. Keys are never shown.

```bash
cyall get roadmap -v
```

Still stuck? [Open an issue](https://github.com/ContextYall/cyall/issues), and leave your API key out of it.
