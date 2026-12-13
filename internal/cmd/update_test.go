package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dector/oir/internal/install"
	"github.com/dector/oir/internal/spec"
	"github.com/dector/oir/internal/store"
	"github.com/urfave/cli/v3"
)

func TestUpdateWithNothingInstalled(t *testing.T) {
	t.Setenv("OIR_DATA_DIR", t.TempDir())

	if got := run(t, "update"); !strings.Contains(got, "no tools installed") {
		t.Fatalf("update output = %q", got)
	}
	if got := run(t, "up"); !strings.Contains(got, "no tools installed") {
		t.Fatalf("up output = %q", got)
	}
}

func TestUpdateSelectedTools(t *testing.T) {
	useTestCatalog(t)
	config := t.TempDir()
	t.Setenv("OIR_CONFIG_DIR", config)
	if err := os.WriteFile(filepath.Join(config, "aliases"), []byte("custom = gh:other/tool@old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	t.Setenv("OIR_DATA_DIR", data)
	for _, key := range []string{"github/dector/ror", "github/other/tool", "github/other/unselected"} {
		dir := filepath.Join(data, "installs", key, "v1")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "binary"), nil, 0755); err != nil {
			t.Fatal(err)
		}
	}

	var got []string
	old := installResolved
	t.Cleanup(func() { installResolved = old })
	installResolved = func(_ context.Context, _ *cli.Command, sp spec.Spec) (*install.Result, error) {
		got = append(got, sp.String())
		return &install.Result{UpToDate: true}, nil
	}

	run(t, "up", "custom", "ror", "gh:DECTOR/ror")
	if want := []string{"github:other/tool", "github:dector/ror"}; !slices.Equal(got, want) {
		t.Fatalf("updated %v, want %v", got, want)
	}

	got = nil
	var out bytes.Buffer
	root := New()
	root.Writer, root.ErrWriter = &out, &out
	err := root.Run(context.Background(), []string{"oir", "update", "gh:other/missing", "unknown", "ror@v1", "ror"})
	if err == nil || !strings.Contains(err.Error(), "3 tool(s) failed to update") {
		t.Fatalf("update error = %v; output: %s", err, &out)
	}
	for _, msg := range []string{"is not installed", "no tool registered", "omit @version"} {
		if !strings.Contains(out.String(), msg) {
			t.Errorf("update output missing %q: %s", msg, &out)
		}
	}
	if want := []string{"github:dector/ror"}; !slices.Equal(got, want) {
		t.Fatalf("updated %v, want %v", got, want)
	}
}

func TestUniqueKeys(t *testing.T) {
	got := uniqueKeys([]store.Installed{
		{Key: "github/o/a", Version: "v1"},
		{Key: "github/o/a", Version: "v2"},
		{Key: "github/o/b", Version: "latest"},
	})
	want := []string{"github/o/a", "github/o/b"}
	if len(got) != len(want) {
		t.Fatalf("uniqueKeys = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("uniqueKeys[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
