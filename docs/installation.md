---
description: "Install hobnob with one command, Homebrew, a .deb, .rpm or .apk package, or go install: a single static binary for macOS and Linux, with shell completion, upgrades and a GitHub Actions setup."
---

# Installation

```bash
curl -fsSL https://github.com/jakesmd/hobnob/releases/latest/download/install.sh | bash
```

The script works on macOS and Linux. It downloads one static binary into
`~/.local/bin`, then runs `hobnob --setup` to set up your shell.

Nothing written yet? `hobnob --demo ask-trivia` runs a taskfile baked into the
binary.

## Homebrew

```bash
brew install jakesmd/tap/hobnob
```

Homebrew sets up tab completion for bash, zsh and fish.

## Linux packages

Each release has a `.deb`, `.rpm` and `.apk` package. They put hobnob in
`/usr/bin` and set up tab completion for bash, zsh and fish. On ARM, swap
`amd64` for `arm64`.

Debian and Ubuntu:

```bash
curl -fsSLO https://github.com/jakesmd/hobnob/releases/latest/download/hobnob_linux_amd64.deb
sudo apt install ./hobnob_linux_amd64.deb
```

Fedora and RHEL:

```bash
sudo dnf install https://github.com/jakesmd/hobnob/releases/latest/download/hobnob_linux_amd64.rpm
```

Alpine, whose packages here aren't signed:

```bash
curl -fsSLO https://github.com/jakesmd/hobnob/releases/latest/download/hobnob_linux_amd64.apk
sudo apk add --allow-untrusted ./hobnob_linux_amd64.apk
```

## Go

With Go 1.24 or later, you can build it yourself:

```bash
go install github.com/jakesmd/hobnob/cmd/hobnob@latest
hobnob --setup
```

## Upgrading

```bash
hobnob --upgrade
```

Downloads the latest release and replaces the running binary with it. Your
shell setup stays as it is. Works outside any taskfile.

If Homebrew installed hobnob, run `brew upgrade hobnob` instead. If a Linux
package did, install the latest package the same way you installed the first.

## GitHub Actions

Add hobnob to any workflow:

```yaml
steps:
  - uses: jakesmd/hobnob@v0
    with: # Pin any released version, or omit `with:` for the latest
      version: v0.18.5

  - run: hobnob deploy
```
