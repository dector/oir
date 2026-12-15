package cmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dector/oir/internal/gh"
	"github.com/dector/oir/internal/install"
	"github.com/dector/oir/internal/link"
	"github.com/dector/oir/internal/registry"
	"github.com/dector/oir/internal/spec"
	"github.com/dector/oir/internal/store"
	"github.com/dector/oir/internal/style"
	"github.com/urfave/cli/v3"
)

func newSelfCommand() *cli.Command {
	return &cli.Command{
		Name:  "self",
		Usage: "Manage Oir itself",
		Commands: []*cli.Command{{
			Name:      "update",
			Aliases:   []string{"up"},
			Usage:     "Update only Oir to its latest release",
			UsageText: "oir self update [flags]",
			Flags:     installControlFlags(),
			Action:    runSelfUpdate,
		}},
	}
}

func runSelfUpdate(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 0 {
		return fmt.Errorf("oir self update does not take arguments")
	}
	if err := validateReplaceFlags(cmd, 1); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate the running oir executable: %w", err)
	}
	github, err := gh.New()
	if err != nil {
		return err
	}
	return updateSelf(ctx, cmd, github, executable, os.Args[0])
}

func updateSelf(ctx context.Context, cmd *cli.Command, backend registry.Backend, executable, invokedAs string) error {
	sp := spec.Spec{Backend: spec.BackendGitHub, Owner: "dector", Repo: "oir"}
	platform := registry.CurrentPlatform()
	target, err := filepath.Abs(executable)
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return fmt.Errorf("resolve executable path: %w", err)
	}

	if root := selfStoreRoot(target); root != "" {
		return updateManagedSelf(ctx, cmd, backend, sp, platform, root, target, invokedAs)
	}

	info, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to replace non-regular executable %s", target)
	}

	release, err := backend.Resolve(ctx, sp.Owner, sp.Repo, "")
	if err != nil {
		return fmt.Errorf("resolve latest oir release: %w", err)
	}
	asset, err := registry.Pick(release.Assets, sp.Repo, platform)
	if err != nil {
		return err
	}

	// Stage beside the running executable so the final rename is on the
	// same filesystem. A failed download or verification leaves it intact.
	dir, err := os.MkdirTemp(filepath.Dir(target), ".oir-update-*")
	if err != nil {
		return fmt.Errorf("stage oir update: %w", err)
	}
	defer os.RemoveAll(dir)

	binary, err := backend.Materialize(ctx, registry.MaterializeRequest{
		Release: release,
		Asset:   asset,
		Dir:     dir,
		Repo:    sp.Repo,
		Log:     cmd.Writer,
	})
	if err != nil {
		return fmt.Errorf("prepare oir update: %w", err)
	}
	if err := os.Chmod(binary, info.Mode().Perm()); err != nil {
		return fmt.Errorf("set oir executable permissions: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := os.Lstat(target)
	if err != nil || !os.SameFile(info, current) {
		return fmt.Errorf("oir executable changed during update: %s", target)
	}
	if cmd.Bool("replace") && !cmd.Bool("no-backup") {
		if err := link.Backup(target); err != nil {
			return err
		}
	}
	if err := os.Rename(binary, target); err != nil {
		return fmt.Errorf("replace oir executable: %w", err)
	}
	fmt.Fprintf(cmd.Writer, "%s oir to %s\n", style.Success("updated"), release.Tag)
	return nil
}

// A store-managed executable must be updated through the installer so
// the release metadata and the launch symlink stay in sync.
func selfStoreRoot(target string) string {
	st, err := store.Default()
	if err != nil {
		return ""
	}
	root, err := filepath.Abs(st.Root)
	if err != nil {
		return ""
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	st.Root = canonical
	if st.Owns(target) {
		return root
	}
	return ""
}

func updateManagedSelf(ctx context.Context, cmd *cli.Command, backend registry.Backend, sp spec.Spec, platform registry.Platform, root, target, invokedAs string) error {
	path, err := exec.LookPath(invokedAs)
	if err != nil {
		return fmt.Errorf("locate the oir launch link: %w", err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != target || info.Mode()&os.ModeSymlink == 0 || filepath.Base(path) != sp.Repo {
		return fmt.Errorf("run oir self update through the oir symlink in your bin directory")
	}
	in := install.New(install.Options{
		Backends:  registry.Backends{string(sp.Backend): backend},
		StoreDir:  root,
		BinDir:    filepath.Dir(path),
		Platform:  platform,
		Reinstall: cmd.Bool("reinstall"),
		Replace:   cmd.Bool("replace"),
		NoBackup:  cmd.Bool("no-backup"),
		Stdout:    cmd.Writer,
		Stderr:    cmd.ErrWriter,
	})
	res, err := in.Run(ctx, sp)
	if err != nil {
		return err
	}
	if !res.UpToDate {
		fmt.Fprintf(cmd.Writer, "%s oir to %s\n", style.Success("updated"), res.Version)
	}
	return nil
}
