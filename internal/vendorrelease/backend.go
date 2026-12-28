// Package vendorrelease installs tools from bundled vendor release recipes.
package vendorrelease

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/dector/oir/internal/archive"
	"github.com/dector/oir/internal/progress"
	"github.com/dector/oir/internal/registry"
	"github.com/dector/oir/internal/style"
	"github.com/itchyny/gojq"
)

type Backend struct {
	platform registry.Platform
	client   *http.Client
}

func New(platform registry.Platform) *Backend {
	return &Backend{platform: platform, client: &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return checkURL(req.URL)
	}}}
}

func (b *Backend) Resolve(ctx context.Context, _, tool, version string) (*registry.Release, error) {
	r, ok := recipes[tool]
	if !ok {
		return nil, fmt.Errorf("no bundled vendor recipe for %q", tool)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if r.latestBinaries != nil {
		address, ok := r.latestBinaries[b.platform]
		if !ok {
			return nil, fmt.Errorf("%s has no bundled recipe for %s/%s", tool, b.platform.OS, b.platform.Arch)
		}
		return b.resolveLatestBinary(ctx, address, version)
	}
	address, ok := r.json.manifests[b.platform]
	if !ok {
		return nil, fmt.Errorf("%s has no bundled recipe for %s/%s", tool, b.platform.OS, b.platform.Arch)
	}
	res, err := b.get(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("fetch release manifest: %w", err)
	}
	defer res.Body.Close()
	const maxManifest = 8 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxManifest+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxManifest {
		return nil, fmt.Errorf("release manifest exceeds %d bytes", maxManifest)
	}
	var input any
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, fmt.Errorf("decode release manifest: %w", err)
	}

	fields, err := queryRelease(ctx, r.json.query, input, b.platform, version)
	if err != nil {
		return nil, err
	}
	return decodeRelease(fields, version, true)
}

func (b *Backend) resolveLatestBinary(ctx context.Context, address, version string) (*registry.Release, error) {
	if version != "" {
		return nil, fmt.Errorf("only the latest release is supported; omit @version")
	}
	res, err := b.get(ctx, address+".sha256")
	if err != nil {
		return nil, fmt.Errorf("fetch binary checksum: %w", err)
	}
	defer res.Body.Close()
	const maxChecksum = 1024
	data, err := io.ReadAll(io.LimitReader(res.Body, maxChecksum+1))
	if err != nil {
		return nil, fmt.Errorf("read binary checksum: %w", err)
	}
	if len(data) > maxChecksum {
		return nil, fmt.Errorf("binary checksum response exceeds %d bytes", maxChecksum)
	}

	// The URL is unversioned. The installer uses the digest to tell whether
	// the binary in the latest slot has changed.
	return decodeRelease(map[string]any{
		"version": "latest", "url": address, "sha256": strings.TrimSpace(string(data)),
	}, version, false)
}

func queryRelease(ctx context.Context, filter string, input any, platform registry.Platform, version string) (map[string]any, error) {
	query, err := gojq.Parse(filter)
	if err != nil {
		return nil, fmt.Errorf("parse release query: %w", err)
	}
	code, err := gojq.Compile(query, gojq.WithVariables([]string{"$os", "$arch", "$version"}))
	if err != nil {
		return nil, fmt.Errorf("compile release query: %w", err)
	}
	it := code.RunWithContext(ctx, input, platform.OS, platform.Arch, version)
	result, ok := it.Next()
	if !ok {
		if version == "" {
			return nil, fmt.Errorf("no current release matches %s/%s", platform.OS, platform.Arch)
		}
		return nil, fmt.Errorf("no release matches version %q on %s/%s", version, platform.OS, platform.Arch)
	}
	if err, ok := result.(error); ok {
		return nil, fmt.Errorf("run release query: %w", err)
	}
	if extra, ok := it.Next(); ok {
		if err, ok := extra.(error); ok {
			return nil, fmt.Errorf("run release query: %w", err)
		}
		return nil, fmt.Errorf("release query matched more than one artifact")
	}
	fields, ok := result.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("release query must return an object")
	}
	return fields, nil
}

var versionRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

func decodeRelease(fields map[string]any, requested string, requiresFull bool) (*registry.Release, error) {
	version, _ := fields["version"].(string)
	if !versionRE.MatchString(version) || strings.HasSuffix(version, ".") {
		return nil, fmt.Errorf("release query returned an invalid version: %q", version)
	}
	if requested != "" && version != requested {
		return nil, fmt.Errorf("release query returned version %q, wanted %q", version, requested)
	}
	address, _ := fields["url"].(string)
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("invalid artifact URL: %w", err)
	}
	if err := checkURL(u); err != nil {
		return nil, fmt.Errorf("invalid artifact URL: %w", err)
	}
	name := path.Base(u.Path)
	if name == "." || name == "/" || strings.HasSuffix(u.Path, "/") {
		return nil, fmt.Errorf("artifact URL has no filename")
	}
	sum, _ := fields["sha256"].(string)
	if _, err := hex.DecodeString(sum); err != nil || len(sum) != 2*sha256.Size {
		return nil, fmt.Errorf("release must provide a SHA-256 checksum")
	}
	return &registry.Release{
		Tag:          version,
		Primary:      &registry.Asset{Name: name, URL: address, Digest: "sha256:" + strings.ToLower(sum)},
		RequiresFull: requiresFull,
	}, nil
}

func (b *Backend) Materialize(ctx context.Context, req registry.MaterializeRequest) (string, error) {
	r, ok := recipes[req.Repo]
	if !ok {
		return "", fmt.Errorf("no bundled vendor recipe for %q", req.Repo)
	}
	if r.latestBinaries == nil && !req.Full {
		return "", fmt.Errorf("%s requires a full vendor bundle", req.Repo)
	}
	download, err := os.CreateTemp(req.Dir, ".oir-download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(download.Name())

	err = b.download(ctx, req, download)
	closeErr := download.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	binary := filepath.Join(req.Dir, r.executable)
	if r.latestBinaries != nil {
		if err := os.Chmod(download.Name(), 0o755); err != nil {
			return "", err
		}
		if err := os.Rename(download.Name(), binary); err != nil {
			return "", err
		}
		return binary, nil
	}
	if err := archive.ExtractPackage(download.Name(), req.Dir); err != nil {
		return "", fmt.Errorf("extract vendor bundle: %w", err)
	}

	info, err := os.Lstat(binary)
	if err != nil {
		return "", fmt.Errorf("locate vendor executable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("vendor entry point %q is not an executable file", r.executable)
	}
	return binary, nil
}

func (b *Backend) download(ctx context.Context, req registry.MaterializeRequest, dst io.Writer) error {
	res, err := b.get(ctx, req.Asset.URL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	prog := progress.New(req.Log, "downloading "+req.Asset.Name, res.ContentLength)
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(dst, h, prog), res.Body); err != nil {
		return err
	}
	prog.Done()
	got := fmt.Sprintf("sha256:%x", h.Sum(nil))
	if got != req.Asset.Digest {
		return fmt.Errorf("checksum mismatch:\n  expected %s\n  actual   %s", req.Asset.Digest, got)
	}
	if req.Log != nil {
		fmt.Fprintf(req.Log, "  %s %s\n", style.Success("verified"), got)
	}
	return nil
}

func (b *Backend) get(ctx context.Context, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if err := checkURL(req.URL); err != nil {
		return nil, err
	}
	res, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", address, res.StatusCode)
	}
	return res, nil
}

func checkURL(u *url.URL) error {
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("expected an HTTPS URL without user info")
	}
	return nil
}
