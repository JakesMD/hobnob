---
description: "Install hobnob with one command or with go install: a single static binary for macOS and Linux, with shell completion, upgrades and a GitHub Actions setup."
---

# Installation

```bash
curl -fsSL https://github.com/jakesmd/hobnob/releases/latest/download/install.sh | bash
```

The script downloads one static binary into `~/.local/bin`, then runs
`hobnob --setup` to set up your shell.

With Go 1.24 or later, you can build it yourself instead:

```bash
go install github.com/jakesmd/hobnob/cmd/hobnob@latest
hobnob --setup
```

Nothing written yet? `hobnob --demo ask-trivia` runs a taskfile baked into the
binary.

## Setting up your shell

`hobnob --setup` is a hobnob task built into hobnob. It asks which shell to
set up, offering the one you're in first, and whether to turn on tab
completion:

```
setup » SHELL_NAME=zsh
setup » COMPLETION=yes
setup $ uname -s # output hidden
setup ✓ 0.0s
setup $ mkdir -p "$(dirname '/home/ada/.config/hobnob/init.zsh')" && printf '%s\n' …
setup ✓ 0.0s
setup $ mkdir -p "$(dirname '/home/ada/.zshrc')" && grep -qxF 'source "$HOME/.config/hobnob/init.zsh"' …
setup ✓ 0.0s
setup » hobnob is set up. Open a new terminal, or run: source /home/ada/.zshrc

        What do you make of hobnob? Tell us at https://github.com/jakesmd/hobnob/discussions
setup ✓ done after 2.4s
```

It writes the PATH and completion lines to `~/.config/hobnob/init.<shell>`
and adds one line to your rc file that sources it. Run it again whenever you
like: it rewrites its own file and never adds the line twice.

Answers can be passed like any task's:

```bash
hobnob --setup SHELL_NAME=fish COMPLETION=no
hobnob --setup --no-input    # your shell, with completion on
```

It sets up bash, zsh and fish. On macOS, bash's lines go in `.bash_profile`,
which Terminal's login shells read. The installer runs setup without
questions when there's no terminal to ask in, and skips it on CI.

## Upgrading

```bash
hobnob --upgrade
```

Downloads the latest release and replaces the running binary with it. Your
shell setup stays as it is. Works outside any taskfile.

## GitHub Actions

Add hobnob to any workflow:

```yaml
steps:
  - uses: jakesmd/hobnob@v0
    with: # Pin any released version, or omit `with:` for the latest
      version: v0.18.5

  - run: hobnob deploy
```
