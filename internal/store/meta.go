package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// metaFile is the manifest written into each version directory.
const metaFile = ".oir.json"

// Meta records the artifact a version was installed from, so a later install
// can tell when a release republishes different bytes under the same version.
type Meta struct {
	Asset   string `json:"asset,omitempty"`
	Digest  string `json:"digest,omitempty"`
	AssetID int64  `json:"asset_id,omitempty"`
	// Binary is the slash-separated path of the linked binary inside the
	// version directory. Empty for installs made before this was recorded.
	Binary string `json:"binary,omitempty"`
	// Full records that the whole release archive was kept rather than only
	// the executable.
	Full bool `json:"full,omitempty"`
	// Companions records the other binaries installed from this release.
	Companions *Companions `json:"companions,omitempty"`
}

type Companions map[string]BinaryMeta

// BinaryMeta identifies one companion asset and its installed binary.
type BinaryMeta struct {
	Asset   string `json:"asset"`
	Digest  string `json:"digest,omitempty"`
	AssetID int64  `json:"asset_id,omitempty"`
	Binary  string `json:"binary"`
}

// RepoMeta records the install choices shared by all versions of a repo.
type RepoMeta struct {
	With []string `json:"with,omitempty"`
}

func (s *Store) ReadRepoMeta(key string) (RepoMeta, error) {
	var m RepoMeta
	_, err := readMeta(s.toolDir(key), &m)

	return m, err
}

func (s *Store) WriteRepoMeta(key string, m RepoMeta) error {
	return writeMeta(s.toolDir(key), m)
}

// ReadMeta returns the metadata recorded for a version. ok is false when no
// metadata has been written, for example installs made before metadata was
// tracked.
func (s *Store) ReadMeta(key, version string) (Meta, bool, error) {
	var m Meta
	ok, err := readMeta(s.Dir(key, version), &m)
	if err != nil {
		return Meta{}, false, err
	}

	return m, ok, nil
}

func readMeta(dir string, dest any) (bool, error) {
	data, err := os.ReadFile(filepath.Join(dir, metaFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return false, err
	}

	return true, nil
}

// WriteMeta records metadata for a version, replacing any previous value.
func (s *Store) WriteMeta(key, version string, m Meta) error {
	return writeMeta(s.Dir(key, version), m)
}

// WriteStagedMeta records a release's metadata before its staging dir is adopted.
func WriteStagedMeta(dir string, m Meta) error {
	return writeMeta(dir, m)
}

func writeMeta(dir string, m any) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".oir-meta-*")
	if err != nil {
		return err
	}
	defer func() {
		if tmp != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, metaFile)); err != nil {
		return err
	}
	tmp = nil

	return nil
}
