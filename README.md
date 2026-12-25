# oir

## Install latest `oir` snapshot

```sh
curl -fsSL https://github.com/dector/oir/releases/download/latest/install.sh | bash
```

## Update Oir itself

```sh
oir self update  # or: oir self up
```

This updates the copy of Oir you're running from the latest `dector/oir`
GitHub release. It verifies the download and leaves your other installed tools
alone. The release must have a build for your platform.

## Install extra binaries from a release

Use `--with <name>` to install another binary alongside the project's main
command. For example, `dector/pwk` publishes `pwk` and `pwkd` separately:

```sh
oir install --with pwkd gh:dector/pwk
```

This selects both assets for your platform and links both commands into the
bin directory. Pass the command name (`pwkd`), not the platform-specific asset
filename (`pwkd-linux-amd64`). Repeat `--with` to add more commands.

Oir saves the extra command names per repository. `oir update` and later
installs without `--with` keep them. Adding another command does not remove any
saved ones; there is no removal flag yet.

Each extra command must come from a separate asset in the same release.
`--with` cannot select another binary from inside the main command's archive.
If a requested asset isn't available for your platform, the install fails
without replacing the existing installation.
