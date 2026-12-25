// Package install orchestrates resolving, downloading and installing a tool
// from a remote registry.
package install

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/dector/oir/internal/link"
	"github.com/dector/oir/internal/registry"
	"github.com/dector/oir/internal/spec"
	"github.com/dector/oir/internal/store"
	"github.com/dector/oir/internal/style"
)

// Options configures an Installer.
type Options struct {
	// Backends maps a spec's backend name to its registry implementation.
	Backends registry.Backends
	// StoreDir is the folder oir keeps installed tools in. The installer
	// never chooses it on its own.
	StoreDir string
	// BinDir is where the user-facing symlinks are created.
	BinDir string
	// Platform is the target platform used to pick release assets.
	Platform registry.Platform
	// NoVerify skips checksum verification (unsafe).
	NoVerify bool
	// Full explicitly requests the default full-bundle mode.
	Full bool
	// OnlyBinary installs just the executable instead of the default full bundle.
	OnlyBinary bool
	// Clear removes the package files when switching to binary-only mode.
	Clear bool
	// Reinstall refreshes files even when the release is already installed.
	Reinstall bool
	// Replace allows taking over unmanaged command paths.
	Replace bool
	// NoBackup disables backups for replaced command paths.
	NoBackup bool
	// With adds named companion binaries to the repo's saved preferences.
	With   []string
	Stdout io.Writer
	Stderr io.Writer
}

// Installer performs installs with a fixed configuration.
type Installer struct {
	Backends   registry.Backends
	Store      *store.Store
	BinDir     string
	Platform   registry.Platform
	NoVerify   bool
	Full       bool
	OnlyBinary bool
	Clear      bool
	Reinstall  bool
	Replace    bool
	NoBackup   bool
	With       []string
	Stdout     io.Writer
	Stderr     io.Writer
}

// New builds an Installer from options.
func New(opts Options) *Installer {
	stdout, stderr := opts.Stdout, opts.Stderr
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}

	return &Installer{
		Backends:   opts.Backends,
		Store:      &store.Store{Root: opts.StoreDir},
		BinDir:     opts.BinDir,
		Platform:   opts.Platform,
		NoVerify:   opts.NoVerify,
		Full:       opts.Full,
		OnlyBinary: opts.OnlyBinary,
		Clear:      opts.Clear,
		Reinstall:  opts.Reinstall,
		Replace:    opts.Replace,
		NoBackup:   opts.NoBackup,
		With:       opts.With,
		Stdout:     stdout,
		Stderr:     stderr,
	}
}

// Result describes a finished install.
type Result struct {
	Spec       spec.Spec
	Version    string
	Asset      string
	Binary     string
	Link       string
	Companions []BinaryLink
	Changed    bool
	UpToDate   bool // the requested version was already installed unchanged
}

type BinaryLink struct {
	Binary string
	Link   string
}

// Run resolves and installs sp.
//
// The backend named by sp downloads the artifact into a staging folder the
// installer assigns. The installer then adopts that folder atomically into the
// store, records metadata, and links the binary into BinDir.
func (in *Installer) Run(ctx context.Context, sp spec.Spec) (*Result, error) {
	if in.Full && in.OnlyBinary {
		return nil, fmt.Errorf("--full and --exe-only are mutually exclusive")
	}

	key := sp.Key()
	prefs, err := in.Store.ReadRepoMeta(key)
	if err != nil {
		return nil, fmt.Errorf("read preferences for %s: %w", sp, err)
	}
	with, err := mergeCompanions(sp.Repo, prefs.With, in.With)
	if err != nil {
		return nil, err
	}

	backend, err := in.Backends.Get(string(sp.Backend))
	if err != nil {
		return nil, err
	}

	name := sp.Repo
	linkPath := filepath.Join(in.BinDir, name)
	// The command names are known before we resolve or unpack the release.
	if err := link.Check("", linkPath, in.Store.Owns, in.Replace); err != nil {
		return nil, err
	}
	for _, companion := range with {
		if err := link.Check("", filepath.Join(in.BinDir, companion), in.Store.Owns, in.Replace); err != nil {
			return nil, err
		}
	}

	rel, err := backend.Resolve(ctx, sp.Owner, sp.Repo, sp.Version)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", sp, err)
	}

	version := rel.Tag
	dir := in.Store.Dir(key, version)

	res := &Result{
		Spec:    sp,
		Version: version,
		Binary:  in.Store.BinaryPath(key, version, name),
		Link:    linkPath,
	}

	if rel.RequiresFull && in.OnlyBinary {
		return nil, fmt.Errorf("%s requires the full bundle; --exe-only is not supported", sp)
	}

	var asset registry.Asset
	if rel.Primary != nil {
		asset = *rel.Primary
	} else {
		asset, err = registry.Pick(rel.Assets, sp.Repo, in.Platform)
		if err != nil {
			return nil, err
		}
	}
	res.Asset = asset.Name
	companions, err := pickCompanions(rel.Assets, asset, with, in.Platform)
	if err != nil {
		return nil, err
	}

	// A corrupt metadata file reads as absent, so the install self-heals by
	// reinstalling and overwriting it.
	meta, hasMeta, _ := in.Store.ReadMeta(key, version)

	// Keep the whole bundle unless executable-only mode was requested.
	full := !in.OnlyBinary
	mode := "full bundle"
	if !full {
		mode = "binary only"
	}
	fmt.Fprintf(in.Stdout, "install mode for %s: %s\n", style.Name(sp.String()), mode)

	// Switching the layout of an existing install doesn't need a download if
	// all requested companions are already installed and unchanged.
	hasInstall := in.Store.Has(key, version)
	companionsCurrent := companionsMatch(dir, companions, meta.Companions)
	prefsChanged := !slices.Equal(with, prefs.With)
	if in.OnlyBinary && hasInstall && companionsCurrent && !in.Reinstall {
		if err := in.switchToBinary(key, name, meta, hasMeta, res); err != nil {
			return nil, err
		}

		return in.finish(key, with, prefsChanged, res, meta.Companions)
	}

	if hasInstall && !in.Reinstall {
		if hasMeta && !assetChanged(meta, asset) && meta.Binary != "" && meta.Full == full && companionsCurrent {
			fmt.Fprintf(in.Stdout, "%s %s %s, already installed\n", style.Muted("skipping"), style.Name(sp.String()), version)
			res.Binary = filepath.Join(dir, filepath.FromSlash(meta.Binary))
			res.UpToDate = true

			return in.finish(key, with, prefsChanged, res, meta.Companions)
		}
		if hasMeta {
			switch {
			case assetChanged(meta, asset):
				fmt.Fprintf(in.Stderr, "%s %s %s changed (%s -> %s), reinstalling\n",
					style.Warn("warn:"), style.Name(sp.String()), version, meta.Asset, asset.Name)
			case meta.Binary == "":
				fmt.Fprintf(in.Stderr, "%s %s %s installed by an older oir, reinstalling\n",
					style.Warn("warn:"), style.Name(sp.String()), version)
			case !companionsCurrent:
				fmt.Fprintf(in.Stderr, "%s %s %s companion assets changed, reinstalling\n",
					style.Warn("warn:"), style.Name(sp.String()), version)
			default:
				fmt.Fprintf(in.Stderr, "%s %s %s switching to the full package layout, reinstalling\n",
					style.Warn("warn:"), style.Name(sp.String()), version)
			}
		}
		// No metadata, or the layout changed: reinstall to record (or refresh)
		// the install. This also backfills metadata for pre-existing installs.
	}

	staging, err := in.Store.Staging(key)
	if err != nil {
		return nil, err
	}
	defer func() {
		if staging != "" {
			os.RemoveAll(staging)
		}
	}()

	var binRel string
	var kept *store.Companions
	if in.OnlyBinary && !in.Clear && hasMeta && !assetChanged(meta, asset) && installedBinary(dir, meta.Binary) {
		// Stage a copy so adding a companion neither drops retained package
		// files nor changes the current install if a download fails.
		if err := os.CopyFS(staging, os.DirFS(dir)); err != nil {
			return nil, fmt.Errorf("keep existing package files: %w", err)
		}
		binRel = meta.Binary
		kept = meta.Companions
		if in.Reinstall {
			if err := in.refreshBinary(ctx, backend, rel, asset, staging, name, binRel); err != nil {
				return nil, err
			}
		}
	} else {
		binRel, err = in.materialize(ctx, backend, rel, asset, staging, name, full)
		if err != nil {
			return nil, err
		}
	}

	installed, err := in.materializeCompanions(ctx, backend, rel, companions, staging, full, kept)
	if err != nil {
		return nil, err
	}
	if err := store.WriteStagedMeta(staging, store.Meta{
		Asset:      asset.Name,
		Digest:     asset.Digest,
		AssetID:    asset.ID,
		Binary:     binRel,
		Full:       full,
		Companions: installed,
	}); err != nil {
		return nil, fmt.Errorf("record install metadata: %w", err)
	}

	res.Binary = filepath.Join(dir, filepath.FromSlash(binRel))
	// A link may have changed since the preflight check.
	for _, binary := range in.linksFor(res, installed) {
		if err := link.Check(binary.Binary, binary.Link, in.Store.Owns, in.Replace); err != nil {
			return nil, err
		}
	}
	if err := in.Store.Adopt(key, version, staging); err != nil {
		return nil, err
	}
	staging = "" // ownership has moved into the store

	return in.finish(key, with, prefsChanged, res, installed)
}

// switchToBinary records binary-only mode for an existing install without
// downloading anything. --clear keeps every linked binary and the metadata.
func (in *Installer) switchToBinary(key, name string, meta store.Meta, hasMeta bool, res *Result) error {
	version := res.Version
	dir := in.Store.Dir(key, version)

	binRel := name
	if hasMeta && meta.Binary != "" {
		binRel = meta.Binary
	}

	if in.Clear {
		keep := []string{binRel}
		if meta.Companions != nil {
			for _, companion := range *meta.Companions {
				keep = append(keep, companion.Binary)
			}
		}
		if err := in.Store.ClearExcept(key, version, keep...); err != nil {
			return err
		}
		fmt.Fprintf(in.Stdout, "%s %s %s, package files removed\n",
			style.Muted("cleared"), style.Name(res.Spec.String()), version)
	} else {
		fmt.Fprintf(in.Stdout, "%s %s %s, binary-only mode (existing package files kept; use --clear to remove them)\n",
			style.Muted("kept"), style.Name(res.Spec.String()), version)
	}

	meta.Binary = binRel
	meta.Full = false
	if err := in.Store.WriteMeta(key, version, meta); err != nil {
		fmt.Fprintf(in.Stderr, "%s record install metadata: %v\n", style.Warn("warning:"), err)
	}

	res.Binary = filepath.Join(dir, filepath.FromSlash(binRel))
	res.UpToDate = true

	return nil
}

func (in *Installer) linksFor(res *Result, companions *store.Companions) []BinaryLink {
	links := []BinaryLink{{Binary: res.Binary, Link: res.Link}}
	if companions != nil {
		dir := in.Store.Dir(res.Spec.Key(), res.Version)
		for _, name := range slices.Sorted(maps.Keys(*companions)) {
			links = append(links, BinaryLink{
				Binary: filepath.Join(dir, filepath.FromSlash((*companions)[name].Binary)),
				Link:   filepath.Join(in.BinDir, name),
			})
		}
	}

	return links
}

func (in *Installer) finish(key string, with []string, prefsChanged bool, res *Result, companions *store.Companions) (*Result, error) {
	links := in.linksFor(res, companions)
	for _, binary := range links {
		changed, err := link.Ensure(binary.Binary, binary.Link, in.Store.Owns, in.Replace, in.NoBackup)
		if err != nil {
			return nil, err
		}
		res.Changed = res.Changed || changed
	}
	res.Companions = links[1:]

	if prefsChanged {
		if err := in.Store.WriteRepoMeta(key, store.RepoMeta{With: with}); err != nil {
			return nil, fmt.Errorf("save preferences for %s: %w", res.Spec, err)
		}
	}

	return res, nil
}

// assetChanged reports whether the release asset differs from the one recorded
// at install time. It compares available digests and asset IDs as well as names.
func assetChanged(m store.Meta, a registry.Asset) bool {
	return !sameAsset(m.Asset, m.Digest, m.AssetID, a)
}

func sameAsset(name, digest string, id int64, asset registry.Asset) bool {
	return name != "" && name == asset.Name &&
		(digest == "" || asset.Digest == "" || digest == asset.Digest) &&
		(id == 0 || asset.ID == 0 || id == asset.ID)
}
