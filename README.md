# oir

## How To

### Install latest `oir` snapshot

```sh
curl -fsSL dector.space/install/oir | bash
```

The installer uses `/usr/local/bin/oir` when run as root and
`$HOME/.local/bin/oir` otherwise.

### Update `oir`

```sh
oir self up  # or `oir self update`
```

### Install extra binaries from a release

Use repeatable `--with <name>` to install another binary alongside the project's main
command. For example, `dector/pwk` publishes `pwk` and `pwkd` separately:

```sh
oir install --with pwkd gh:dector/pwk
```

Oir remembers that choice and will use it for further updates.

Each extra command must come from a separate asset in the same release.
`--with` cannot select another binary from inside the main command's archive.

