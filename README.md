# tilde

A small dotfiles manager for Linux and macOS across several machines.

- **Readable repo.** The repo mirrors `$HOME`, so `ls` shows what every host gets.
- **Few concepts.** There are layers, links and a plan, and nothing else.
- **Safe.** Every change is shown as a plan first, and nothing in `$HOME` is ever deleted. Files that would be overwritten are backed up.
- **One-command bootstrap.** A fresh machine goes from nothing to a reviewed plan in one command.

## Install

On a new machine, with `git` installed:

```sh
curl -fsSL https://github.com/jamesjacobson/tilde/releases/latest/download/install.sh | sh -s -- <dotfiles-git-url>
```

This installs `tilde` into `~/.local/bin`, clones your repo to `~/.dotfiles` and shows the plan for you to confirm. Leave off the URL to install only the binary.

With a Go toolchain, you can instead run `go install github.com/jamesjacobson/tilde@latest`.

## Quickstart

Start a repo from the files you already have. This example assumes `~/.zshrc` exists:

```sh
mkdir -p ~/.dotfiles
git -C ~/.dotfiles init -q
tilde adopt ~/.zshrc --yes
tilde which ~/.zshrc
tilde plan
```

`adopt` moves `~/.zshrc` to `~/.dotfiles/home/.zshrc` and links it back, and `plan` then reports `No changes.` Commit and push the repo as usual. On another machine, `tilde init <git-url>` clones it and applies it.

Day to day:

```sh
tilde plan            # what would change? exit 0: nothing, 2: changes pending, 1: errors
tilde apply           # show the plan, ask, then do exactly that
```

## Mental model

1. The repo mirrors `$HOME` in up to three layers: `home/`, `os/<os>/` and `host/<host>/`.
2. For each target path, the most specific layer that has the file wins and replaces the others completely.
3. Each target comes from exactly one source file.
4. Files are symlinked by default. Files matched by `copy` in `tilde.toml` are copied instead.
5. Only files are linked, never directories.
6. `tilde plan` compares the repo with `$HOME` and lists every action it would take.
7. `tilde apply` shows that plan, asks, and then carries out exactly that plan.
8. Anything that would be overwritten is moved to a backup first.
9. To share most of a file across hosts, use the program's own include mechanism and put the host-specific part in an overlay. See [docs/recipes.md](docs/recipes.md).

## Repo layout

```text
~/.dotfiles/
├── tilde.toml                         # optional
├── Brewfile, bootstrap.sh, README…    # anything outside the layers is never deployed
├── home/                              # base layer → $HOME
│   ├── .zshrc                         # ends with: [ -f ~/.zshrc.local ] && source ~/.zshrc.local
│   ├── .gitconfig                     # contains: [include] path = ~/.gitconfig.local
│   └── .config/nvim/init.lua
├── os/
│   ├── darwin/.zshrc.local
│   └── linux/.config/foot/foot.ini
└── host/
    └── work-mbp/.gitconfig.local
```

`tilde.toml` is optional. Every key in it is optional, and unknown keys are an error:

```toml
copy   = ["home/.ssh/config"]   # repo-relative globs, layer included
ignore = ["**/*.swp"]           # added to the built-in ignores
```

Globs are relative to the repo. `*` matches within one path segment, and `**` matches any number of segments. A target is copied if any of its sources matches `copy`, so a host overlay of a copied file is copied too.

These files are always ignored, in every layer: `.DS_Store`, `._*`, `Thumbs.db`, `.git`, `.gitkeep`, `*.swp`, `*.swo`, `*~`, `.#*` and `#*#`. Files ending in `.tmpl` are reserved for future templating, so tilde skips them with a warning.

## Which OS, host and repo

- **OS:** `darwin` or `linux`.
- **Host:** the contents of `~/.config/tilde/host` if that file exists, otherwise the short host name.
- **Repo:** `--dir`, then `$TILDE_DIR`, then `~/.config/tilde/dir` (written by `tilde init --dir`), then `~/.dotfiles`.

## Commands

| Command | What it does |
| --- | --- |
| `tilde init <git-url> [--dir D] [--yes]` | Clones the repo (default `~/.dotfiles`), then runs `apply`. |
| `tilde plan [--dir D]` | Read-only. Prints changes, conflicts with diffs, errors and warnings. Exits `0` if there are no changes, `2` if changes are pending, `1` on errors. |
| `tilde apply [--dir D] [--yes]` | Prints the plan, asks, then executes it. `--yes` skips the question but still prints the plan. Without a terminal it refuses unless `--yes` is given. |
| `tilde adopt <path> [--os\|--host] [--force] [--yes] [--dir D]` | Moves a file from `$HOME` into `home/` (or `os/<os>/`, `host/<host>/`) and links it back. Refuses likely secrets without `--force`. |
| `tilde which <path> [--dir D]` | Shows which layer provides a target, which layers it overrides, and whether it is a link or a copy. |

## Safety

- `apply` changes nothing that isn't in the plan it printed. Before each action it checks the target again, and it stops if anything changed since planning.
- A file that would be overwritten is moved to `~/.local/state/tilde/backup/<time>/<path>` first.
- Errors block `apply`. Errors include a directory where a file belongs, a file where a directory is needed, an unreadable source, or a path that is a file in one layer and a directory in another.
- Stale targets are pruned only if they are still symlinks into the repo. tilde reads the list of managed targets from `~/.local/state/tilde/managed`, which it rewrites after each successful apply. Stale copies, and links you replaced with your own files, are only reported.
- `adopt` refuses likely secrets (`~/.ssh/id_*`, `*.pem`, `*.key`, `.env`, `.netrc`, cloud credentials, and so on) unless you pass `--force`. Keep secrets out of the repo. [docs/recipes.md](docs/recipes.md) shows how to use untracked `*.local` files for them.

tilde never runs scripts, installs packages or merges files. See [DESIGN.md](DESIGN.md) for the full design and its open questions.
