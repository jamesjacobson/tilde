# Recipes

tilde replaces whole files and never merges them. To share most of a file across machines, keep the shared part in `home/` and let the program include a second, smaller file. That file can come from an `os/` or `host/` overlay, or it can be a machine-only file that the repo never contains.

Each recipe shows the repo files and the resulting `$HOME`. The examples use a host named `work-mbp` (see "Which OS, host and repo" in the [README](../README.md)).

## Git: `[include]`

Repo:

```text
home/.gitconfig
host/work-mbp/.gitconfig.local
```

`home/.gitconfig`:

```ini
[user]
    name = Ada Lovelace
    email = ada@example.org
[include]
    path = ~/.gitconfig.local
```

`host/work-mbp/.gitconfig.local`:

```ini
[user]
    email = ada@work.example.com
```

`$HOME` on `work-mbp`:

```text
~/.gitconfig       -> ~/.dotfiles/home/.gitconfig
~/.gitconfig.local -> ~/.dotfiles/host/work-mbp/.gitconfig.local
```

`git config user.email` prints `ada@work.example.com` on `work-mbp` and `ada@example.org` everywhere else. Git silently skips an include whose file doesn't exist, and settings that come later win, so the include goes at the end.

## Zsh and Bash: `source`

Repo:

```text
home/.zshrc
os/darwin/.zshrc.local
```

`home/.zshrc` ends with:

```sh
[ -f ~/.zshrc.local ] && source ~/.zshrc.local
```

`os/darwin/.zshrc.local`:

```sh
export HOMEBREW_NO_ANALYTICS=1
path=(/opt/homebrew/bin $path)
```

`$HOME` on a Mac:

```text
~/.zshrc       -> ~/.dotfiles/home/.zshrc
~/.zshrc.local -> ~/.dotfiles/os/darwin/.zshrc.local
```

On Linux there is no `~/.zshrc.local` unless you create one, and the `[ -f … ]` guard makes that fine. Bash works the same way with `~/.bashrc` and `~/.bashrc.local`.

## SSH: `Include`

Repo:

```text
tilde.toml
home/.ssh/config
host/work-mbp/.ssh/config.local
```

`tilde.toml`:

```toml
copy = ["home/.ssh/config", "**/.ssh/config.local"]
```

`home/.ssh/config`:

```text
Include ~/.ssh/config.local

Host *
    ServerAliveInterval 60
```

`host/work-mbp/.ssh/config.local`:

```text
Host bastion
    HostName bastion.work.example.com
    User ada
```

`$HOME` on `work-mbp`:

```text
~/.ssh/config        (copy of home/.ssh/config)
~/.ssh/config.local  (copy of host/work-mbp/.ssh/config.local)
```

Put `Include` at the top. For each option, ssh uses the first value it finds, so the included, more specific settings have to come before `Host *`. An `Include` that matches no file is ignored. The files are copied rather than linked so that they keep their own permissions: tilde copies the source's mode bits, so `chmod 600` the files in the repo if you want `0600` in `$HOME`.

## Secrets and machine-only settings

Keep secrets out of the repo. Any path the repo doesn't provide belongs to you, and tilde never touches it. So source a machine-only file that you create by hand or with a password-manager CLI.

Repo:

```text
.gitignore
home/.zshrc
```

`home/.zshrc` ends with:

```sh
[ -f ~/.zshrc.local ] && source ~/.zshrc.local
[ -f ~/.secrets.local ] && source ~/.secrets.local
```

`.gitignore` at the repo root is outside the layers, so it is never deployed. It guards against committing a secret by accident:

```gitignore
.secrets.local
.env
*.pem
*.key
```

`$HOME`:

```text
~/.zshrc         -> ~/.dotfiles/home/.zshrc
~/.secrets.local    (yours; not in the repo, never touched by tilde)
```

Create it by hand (`chmod 600 ~/.secrets.local`), or fill it from a password manager, for example `op read op://Private/github/token`. `tilde adopt` refuses files that look like secrets (`~/.ssh/id_*`, `*.pem`, `*.key`, `.env`, `.netrc`, `~/.aws/credentials`, …) unless you pass `--force`.

Use the same pattern for settings that only make sense on one machine and aren't worth an overlay. Create `~/.gitconfig.local` or `~/.zshrc.local` by hand on that machine. Just don't also add an overlay for the same path, because then tilde would treat your file as a conflict, back it up and link the overlay.
