# tilde — design (v1)

A lightweight dotfiles manager for Linux and macOS across multiple hosts.

## Goals

- **Readable repo:** you can tell what any host gets by browsing the repo with `ls`.
- **Minimal concepts:** layers, links, and a plan. Nothing else.
- **Safe:** every change is shown as a plan before it happens, and nothing in `$HOME` is ever deleted.
- **One-command bootstrap:** a fresh machine goes from nothing to a reviewed plan in one command.

## Non-goals (v1)

- **Templating:** the `.tmpl` suffix is reserved; v1 warns about such files and skips them.
- **Merging, appending or patching files:** overlays replace whole files.
- **Packages:** use a `Brewfile` or `packages.txt` yourself.
- **Scripts or hooks:** tilde never runs user code.
- **Secrets or encryption:** keep them out of the repo and use untracked `*.local` includes or a password-manager CLI.
- **Profiles, distro-level OS layers, git wrappers.**

## Mental model

1. The repo mirrors `$HOME` in up to three layers: `home/`, `os/<os>/`, `host/<host>/`.
2. For each target path, the most specific layer that has the file wins, and it replaces the others completely.
3. Each target comes from exactly one source file.
4. Files are symlinked by default. Paths listed under `copy` in `tilde.toml` are copied instead.
5. Only files are linked, never directories.
6. `tilde plan` compares the repo with `$HOME` and lists every action it would take.
7. `tilde apply` shows that plan, asks, and then carries out exactly that plan.
8. Anything that would be overwritten is moved to a backup first.
9. To share most of a file across hosts, use the program's own include mechanism (`[include]`, `source`, `Include`) and put the host-specific part in an overlay.

## Repo layout

```text
~/.dotfiles/
├── tilde.toml                         # optional
├── bootstrap.sh                       # optional, user-owned; tilde never runs it
├── Brewfile                           # optional, user-owned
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

```toml
# tilde.toml — every key optional; unknown keys are an error
copy   = ["home/.ssh/config"]          # repo-relative globs, layer included
ignore = ["**/*.swp"]                  # added to built-ins (.DS_Store, etc.)
```

## Commands

| Command | Behaviour |
| --- | --- |
| `tilde init <git-url> [--dir D]` | Clones the repo (default `~/.dotfiles`), then runs `apply`. |
| `tilde plan` | Read-only. Prints actions, diffs, conflicts, errors and warnings. Exits `0` if there are no changes, `2` if changes are pending, `1` on error. |
| `tilde apply [--yes]` | Prints the plan, asks for confirmation, executes. `--yes` skips the prompt but still prints the plan. |
| `tilde adopt <path> [--os\|--host]` | Moves a file from `$HOME` into the repo (`home/` by default) and links it back. Refuses likely secrets (`~/.ssh/id_*`, `*.pem`, `.env`, …) without `--force`. |
| `tilde which <path>` | Shows which layer provides the target, which layers it overrides, and whether it's a link or a copy. |

Bootstrap on a new machine (requires `git`):

```sh
curl -fsSL https://github.com/<owner>/tilde/releases/latest/download/install.sh | sh -s -- <dotfiles-git-url>
```

`install.sh` puts the binary in `~/.local/bin` and, if given a URL, runs `tilde init`. tilde is written in Go and ships as static binaries via GitHub Releases. `go install` also works.

## Precedence and resolution

- **OS** is `darwin` or `linux`, from `uname`.
- **Host** is the contents of `~/.config/tilde/host` if that file exists, otherwise `hostname -s`.
- **Repo path** is `--dir`, then `$TILDE_DIR`, then `~/.config/tilde/dir`, then `~/.dotfiles`.
- **Layer order** is `home/` < `os/<os>/` < `host/<host>/`. The highest layer containing a path wins, and the whole file is used.
- **Ignored paths** match `ignore` plus the built-in list (`.DS_Store`, `._*`, `Thumbs.db`, `.git`, `.gitkeep`, `*.swp`, `*.swo`, `*~`, `.#*`, `#*#`, matched by base name). They are never deployed from any layer. A matching directory is skipped entirely.
- **Link or copy:** a target is copied if *any* of its sources matches `copy`, whether that's the winning source or one it overrides. Otherwise it is symlinked. So copy mode carries across layers: listing `home/.ssh/config` also copies a `host/<host>/.ssh/config` overlay, and an overlay can never silently turn a copy into a symlink. `tilde which` shows the mode.
- **Anything outside the layer directories** in the repo (README, scripts, Brewfile) is never deployed.

## Safety guarantees

1. **Plan first.** `apply` never changes anything that isn't in the plan it printed. Before each action it checks the filesystem again, and aborts if anything changed since planning.
2. **No deletion.** A file that would be overwritten (a conflict) is moved to `~/.local/state/tilde/backup/<timestamp>/<path>` first. The diff appears in the plan.
3. **Errors block.** Type mismatches (a directory where a file is expected, or the reverse) and unreadable sources are errors. `apply` won't run while any error is present.
4. **Pruning is narrow.** Pruning uses `~/.local/state/tilde/managed`, a plain-text list of targets that is rewritten after each successful apply.
   - A stale target is removed only if it is still a symlink pointing into the repo.
   - Stale copies and replaced links are only reported, never removed.
   - If the manifest is lost, stale links simply aren't pruned. Nothing unsafe happens.
5. **No hidden state for drift.** Drift is always computed by comparing the repo with what's on disk. If a link was replaced by a regular file, the plan shows a diff, and re-linking backs up that file first.
6. **Permissions.** Copies keep the source file's mode bits. Files that need strict modes (`0600`) should be in copy mode.
7. **Secrets guardrail on `adopt`**, as described in the command table.

## Open questions

- **Profiles:** add a `profile/` layer between `os` and `host` (e.g. `profile/10-work/`), ordered by two-digit prefix or lexicographically, with a per-host opt-in? Revisit once duplicating files across `host/` directories becomes painful.
- **Templating:** revisit when the first file that can't use an include differs across more than two hosts. The candidate is substitution only (`{{os}}`, `{{host}}`, env vars) with no logic.
- **Copy-mode drift:** is a manual copy-back enough, or does `re-adopt` earn its place after v1?
- **Post-apply reloads** (`tmux source-file`, `killall Dock`): still a non-goal, or a single opt-in hook later?
- **Distro layers:** are they ever needed for dotfiles, as opposed to packages?
- **Homebrew tap** after v1.
