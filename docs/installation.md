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
