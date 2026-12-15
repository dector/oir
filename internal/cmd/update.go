package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/dector/oir/internal/spec"
	"github.com/dector/oir/internal/store"
	"github.com/dector/oir/internal/style"
	"github.com/urfave/cli/v3"
)

func newUpdateCommand() *cli.Command {
	return &cli.Command{
		Name:      "update",
		Aliases:   []string{"up"},
		Usage:     "Update selected installed tools (or all installed tools) to their latest releases",
		UsageText: "oir update [flags] [tool ...]",
		Flags: append(installControlFlags(), []cli.Flag{
			&cli.BoolFlag{
				Name:  "no-verify",
				Usage: "Skip checksum verification (unsafe)",
			},
			&cli.StringFlag{
				Name:  "bin",
				Usage: "Directory to symlink the binary into",
				Value: defaultBinDir(),
			},
		}...),
		Action: runUpdate,
	}
}

func runUpdate(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if err := validateReplaceFlags(cmd, len(args)); err != nil {
		return err
	}

	warnRootBinDir(cmd, os.Geteuid())

	st, err := store.Default()
	if err != nil {
		return err
	}

	installed, err := st.List()
	if err != nil {
		return err
	}

	keys := uniqueKeys(installed)
	if len(args) == 0 && len(keys) == 0 {
		fmt.Fprintln(cmd.Writer, style.Muted("no tools installed"))

		return nil
	}

	var updated, current int
	var failed []string
	recordFailure := func(name string, err error) {
		fmt.Fprintf(cmd.ErrWriter, "%s: %s\n", style.Name(name), style.Error(err.Error()))
		failed = append(failed, name)
	}

	var targets []spec.Spec
	if len(args) == 0 {
		for _, key := range keys {
			sp, err := spec.FromKey(key)
			if err != nil {
				recordFailure(key, err)
				continue
			}
			targets = append(targets, sp)
		}
	} else {
		targets = resolveUpdateTargets(ctx, cmd, args, keys, recordFailure)
	}

	for _, sp := range targets {
		res, err := installResolved(ctx, cmd, sp)
		if err != nil {
			recordFailure(sp.String(), err)
			continue
		}

		if res.UpToDate {
			current++
		} else {
			updated++
			fmt.Fprintf(cmd.Writer, "%s %s to %s\n", style.Success("updated"), style.Name(sp.String()), res.Version)
		}
	}

	fmt.Fprintf(cmd.Writer, "\n%s, %d up to date", style.Success(fmt.Sprintf("%d updated", updated)), current)
	if len(failed) > 0 {
		fmt.Fprintf(cmd.Writer, ", %s", style.Error(fmt.Sprintf("%d failed: %s", len(failed), strings.Join(failed, ", "))))
	}
	fmt.Fprintln(cmd.Writer)

	if len(failed) > 0 {
		return fmt.Errorf("%d tool(s) failed to update", len(failed))
	}

	return nil
}

func resolveUpdateTargets(ctx context.Context, cmd *cli.Command, args, keys []string, recordFailure func(string, error)) []spec.Spec {
	installed := make(map[string]bool, len(keys))
	for _, key := range keys {
		installed[key] = true
	}

	seen := make(map[string]bool)
	var targets []spec.Spec
	for _, arg := range args {
		if strings.Contains(arg, "@") {
			recordFailure(arg, fmt.Errorf("update only supports the latest release; omit @version"))
			continue
		}
		resolved, err := resolveToolArgument(ctx, cmd, arg, nil)
		if err != nil {
			recordFailure(arg, err)
			continue
		}
		sp := resolved.Spec
		key := sp.Key()
		if !installed[key] {
			recordFailure(arg, fmt.Errorf("%s is not installed", key))
			continue
		}
		if !seen[key] {
			seen[key] = true
			sp.Version = "" // Aliases select a repository, not a release to update to.
			targets = append(targets, sp)
		}
	}

	return targets
}

// uniqueKeys returns the distinct store keys in list order. List is already
// sorted, so keys only need to be deduplicated against their neighbour.
func uniqueKeys(list []store.Installed) []string {
	keys := make([]string, 0, len(list))
	for _, it := range list {
		if len(keys) == 0 || keys[len(keys)-1] != it.Key {
			keys = append(keys, it.Key)
		}
	}

	return keys
}
