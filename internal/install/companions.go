package install

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/dector/oir/internal/registry"
	"github.com/dector/oir/internal/store"
)

// Keep companion packages separate from each other and the primary bundle.
const companionDir = ".oir-companions"

var commandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func mergeCompanions(repo string, saved, requested []string) ([]string, error) {
	names := make(map[string]string)
	for _, name := range slices.Concat(saved, requested) {
		folded := strings.ToLower(name)
		if !commandName.MatchString(name) || !filepath.IsLocal(name) || strings.HasSuffix(name, ".") {
			return nil, fmt.Errorf("invalid companion command name %q", name)
		}
		if strings.EqualFold(name, repo) {
			return nil, fmt.Errorf("companion %q is already the primary command", name)
		}
		if _, ok := names[folded]; !ok {
			names[folded] = name
		}
	}

	return slices.Sorted(maps.Values(names)), nil
}

func pickCompanions(assets []registry.Asset, primary registry.Asset, names []string, platform registry.Platform) (map[string]registry.Asset, error) {
	companions := make(map[string]registry.Asset, len(names))
	used := map[string]string{primary.Name: "primary command"}
	for _, name := range names {
		asset, err := registry.PickCompanion(assets, name, platform)
		if err != nil {
			return nil, fmt.Errorf("companion %q: %w", name, err)
		}
		if other, ok := used[asset.Name]; ok {
			return nil, fmt.Errorf("companion %q needs a separate release asset: %q is already selected for %s", name, asset.Name, other)
		}
		used[asset.Name] = name
		companions[name] = asset
	}

	return companions, nil
}

func companionsMatch(dir string, assets map[string]registry.Asset, installed *store.Companions) bool {
	if installed == nil {
		return len(assets) == 0
	}
	if len(assets) != len(*installed) {
		return false
	}
	for name, asset := range assets {
		m := (*installed)[name]
		if !companionCurrent(dir, m, asset) {
			return false
		}
	}

	return true
}

func companionCurrent(dir string, m store.BinaryMeta, asset registry.Asset) bool {
	return sameAsset(m.Asset, m.Digest, m.AssetID, asset) && installedBinary(dir, m.Binary)
}

func installedBinary(dir, binary string) bool {
	path := filepath.FromSlash(binary)
	if !filepath.IsLocal(path) {
		return false
	}
	info, err := os.Lstat(filepath.Join(dir, path))

	return err == nil && info.Mode().IsRegular()
}

func (in *Installer) materializeCompanions(ctx context.Context, backend registry.Backend, rel *registry.Release, assets map[string]registry.Asset, staging string, full bool, kept *store.Companions) (*store.Companions, error) {
	if len(assets) == 0 {
		return nil, nil
	}
	root := filepath.Join(staging, companionDir)
	if err := os.Mkdir(root, 0o755); err != nil {
		info, statErr := os.Lstat(root)
		if kept == nil || !os.IsExist(err) || statErr != nil || !info.IsDir() {
			return nil, fmt.Errorf("create companion directory: %w", err)
		}
	}

	installed := make(store.Companions, len(assets))
	for _, name := range slices.Sorted(maps.Keys(assets)) {
		asset := assets[name]
		dir := filepath.Join(root, name)
		if kept != nil {
			if m, ok := (*kept)[name]; ok {
				if companionCurrent(staging, m, asset) {
					if in.Reinstall {
						if err := in.refreshBinary(ctx, backend, rel, asset, staging, name, m.Binary); err != nil {
							return nil, fmt.Errorf("reinstall companion %q: %w", name, err)
						}
						m.Asset, m.Digest, m.AssetID = asset.Name, asset.Digest, asset.ID
					}
					installed[name] = m
					continue
				}
				if err := os.RemoveAll(dir); err != nil {
					return nil, err
				}
			}
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create package directory for companion %q: %w", name, err)
		}
		binary, err := in.materialize(ctx, backend, rel, asset, dir, name, full)
		if err != nil {
			return nil, fmt.Errorf("install companion %q: %w", name, err)
		}
		installed[name] = store.BinaryMeta{
			Asset:   asset.Name,
			Digest:  asset.Digest,
			AssetID: asset.ID,
			Binary:  filepath.ToSlash(filepath.Join(companionDir, name, binary)),
		}
	}

	return &installed, nil
}

// refreshBinary replaces one binary in a staged copy without dropping other
// files from the original bundle.
func (in *Installer) refreshBinary(ctx context.Context, backend registry.Backend, rel *registry.Release, asset registry.Asset, staging, name, binRel string) error {
	dir, err := os.MkdirTemp(staging, ".refresh-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	binary, err := in.materialize(ctx, backend, rel, asset, dir, name, false)
	if err != nil {
		return err
	}
	return os.Rename(filepath.Join(dir, filepath.FromSlash(binary)), filepath.Join(staging, filepath.FromSlash(binRel)))
}

func (in *Installer) materialize(ctx context.Context, backend registry.Backend, rel *registry.Release, asset registry.Asset, dir, name string, full bool) (string, error) {
	path, err := backend.Materialize(ctx, registry.MaterializeRequest{
		Release:  rel,
		Asset:    asset,
		Dir:      dir,
		Repo:     name,
		Full:     full,
		NoVerify: in.NoVerify,
		Log:      in.Stderr,
	})
	if err != nil {
		return "", err
	}

	binary, err := filepath.Rel(dir, path)
	if err != nil || binary == "." || !filepath.IsLocal(binary) {
		return "", fmt.Errorf("binary %s is outside the install dir", path)
	}

	return filepath.ToSlash(binary), nil
}
