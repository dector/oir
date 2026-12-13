package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dector/oir/internal/registry"
	"github.com/dector/oir/internal/store"
	"github.com/urfave/cli/v3"
)

func TestSelfCommand(t *testing.T) {
	if got := run(t, "self"); !strings.Contains(got, "update, up") {
		t.Fatalf("self help missing update and its alias:\n%s", got)
	}
	for _, name := range []string{"update", "up"} {
		err := New().Run(context.Background(), []string{"oir", "self", name, "another-tool"})
		if err == nil || !strings.Contains(err.Error(), "does not take arguments") {
			t.Errorf("self %s with an argument: got %v", name, err)
		}
	}
}

func TestSelfUpdateStandalone(t *testing.T) {
	for _, fail := range []bool{false, true} {
		name := "success"
		if fail {
			name = "failed download"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("OIR_DATA_DIR", filepath.Join(dir, "store"))
			executable := filepath.Join(dir, "oir-old")
			writeSelfTestBinary(t, executable)
			link := filepath.Join(dir, "oir")
			if err := os.Symlink(executable, link); err != nil {
				t.Fatal(err)
			}
			backend := &selfTestBackend{t: t, fail: fail}
			var out bytes.Buffer
			err := updateSelf(context.Background(), &cli.Command{Writer: &out}, backend, link, link)
			want := "new binary"
			if fail {
				want = "old binary"
				if err == nil || !strings.Contains(err.Error(), "download failed") {
					t.Fatalf("expected download failure, got %v", err)
				}
			} else if err != nil || !strings.Contains(out.String(), "updated oir to latest") {
				t.Fatalf("update returned %v, output: %s", err, &out)
			}
			checkSelfTestBinary(t, link, want)
			if got, err := os.Readlink(link); err != nil || got != executable {
				t.Fatalf("launch symlink changed: %q, %v", got, err)
			}
			if info, err := os.Stat(executable); err != nil || info.Mode().Perm() != 0o700 {
				t.Fatalf("executable permissions changed: %v, %v", info, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
				t.Fatalf("unexpected files after update: %v, %v", entries, err)
			}
		})
	}
}

func TestSelfUpdateManaged(t *testing.T) {
	dir := t.TempDir()
	st := &store.Store{Root: filepath.Join(dir, "store")}
	t.Setenv("OIR_DATA_DIR", st.Root)
	const key = "github/dector/oir"
	executable := st.BinaryPath(key, "latest", "oir")
	writeSelfTestBinary(t, executable)
	if err := st.WriteMeta(key, "latest", store.Meta{Asset: "old asset", Binary: "oir", Full: true}); err != nil {
		t.Fatal(err)
	}
	other := st.BinaryPath("github/dector/ror", "latest", "ror")
	writeSelfTestBinary(t, other)
	link := filepath.Join(dir, "oir")
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}

	backend := &selfTestBackend{t: t}
	var out bytes.Buffer
	cmd := &cli.Command{Writer: &out, ErrWriter: &out}
	if err := updateSelf(context.Background(), cmd, backend, executable, link); err != nil {
		t.Fatal(err)
	}
	checkSelfTestBinary(t, link, "new binary")
	checkSelfTestBinary(t, other, "old binary")
	meta, ok, err := st.ReadMeta(key, "latest")
	if err != nil || !ok || meta.Asset != selfTestAsset().Name {
		t.Fatalf("metadata was not updated: %+v, %v", meta, err)
	}
	if got, err := os.Readlink(link); err != nil || got != executable {
		t.Fatalf("launch symlink changed: %q, %v", got, err)
	}
}

func writeSelfTestBinary(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old binary"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func checkSelfTestBinary(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Errorf("read %s: got %q, %v; want %q", path, got, err, want)
	}
}

type selfTestBackend struct {
	t    *testing.T
	fail bool
}

func selfTestAsset() registry.Asset {
	p := registry.CurrentPlatform()
	return registry.Asset{Name: "oir-" + p.OS + "-" + p.Arch + "-abcdef0.tar.gz"}
}

func (b *selfTestBackend) Resolve(_ context.Context, owner, repo, version string) (*registry.Release, error) {
	if owner != "dector" || repo != "oir" || version != "" {
		b.t.Fatalf("unexpected release request: %s/%s@%s", owner, repo, version)
	}
	return &registry.Release{Tag: "latest", Assets: []registry.Asset{selfTestAsset()}}, nil
}

func (b *selfTestBackend) Materialize(_ context.Context, req registry.MaterializeRequest) (string, error) {
	if req.Asset != selfTestAsset() || req.NoVerify || req.Repo != "oir" {
		b.t.Fatalf("unexpected materialize request: %+v", req)
	}
	path := filepath.Join(req.Dir, "oir")
	if err := os.WriteFile(path, []byte("new binary"), 0o755); err != nil {
		return "", err
	}
	if b.fail {
		return "", errors.New("download failed")
	}
	return path, nil
}
