// Package spec parses tool specifications such as "gh:dector/ror".
package spec

import (
	"fmt"
	"regexp"
	"strings"
)

// Backend identifies where a tool is fetched from.
type Backend string

// Supported backends.
const (
	BackendGitHub Backend = "github"
	BackendVendor Backend = "vendor"
)

// Spec describes a tool to install.
type Spec struct {
	Backend Backend
	Owner   string
	Repo    string
	Version string // empty means "latest"
}

// String returns the canonical form, e.g. "github:dector/ror".
func (s Spec) String() string {
	out := string(s.Backend) + ":"
	if s.Backend != BackendVendor {
		out += s.Owner + "/"
	}
	out += s.Repo
	if s.Version != "" {
		out += "@" + s.Version
	}
	return out
}

// Key returns the store-relative directory path, e.g. "github/dector/ror".
// The backend names the host, and owner/repo nest underneath it.
func (s Spec) Key() string {
	owner := s.Owner
	if s.Backend == BackendVendor {
		// Retain the three-component store layout without exposing a namespace.
		owner = "bundled"
	}
	return strings.ToLower(fmt.Sprintf("%s/%s/%s", s.Backend, owner, s.Repo))
}

// FromKey is the inverse of Key: it turns a store key such as
// "github/dector/ror" back into a Spec. The returned spec has no version,
// so callers that resolve "latest" can use it directly.
func FromKey(key string) (Spec, error) {
	backend, rest, ok := strings.Cut(strings.TrimSpace(key), "/")
	if !ok {
		return Spec{}, fmt.Errorf("invalid store key %q: want backend/owner/repo", key)
	}
	owner, repo, ok := strings.Cut(rest, "/")
	if !ok || !nameRE.MatchString(owner) || !nameRE.MatchString(repo) {
		return Spec{}, fmt.Errorf("invalid store key %q: want backend/owner/repo", key)
	}

	switch strings.ToLower(backend) {
	case string(BackendGitHub), "gh":
		return Spec{Backend: BackendGitHub, Owner: owner, Repo: repo}, nil
	case string(BackendVendor):
		if owner != "bundled" {
			return Spec{}, fmt.Errorf("invalid vendor store key %q", key)
		}
		return Spec{Backend: BackendVendor, Repo: repo}, nil
	default:
		return Spec{}, fmt.Errorf("invalid store key %q: unknown backend %q", key, backend)
	}
}

var nameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Parse parses GitHub specs and vendor specs such as "vendor:flutter".
func Parse(raw string) (Spec, error) {
	rest := strings.TrimSpace(raw)
	if rest == "" {
		return Spec{}, fmt.Errorf("empty tool spec")
	}

	backend := BackendGitHub
	if i := strings.Index(rest, ":"); i >= 0 {
		switch prefix := strings.ToLower(rest[:i]); prefix {
		case "gh", "github":
			backend = BackendGitHub
		case "vendor":
			backend = BackendVendor
		default:
			return Spec{}, fmt.Errorf("unknown backend %q (supported: gh, vendor)", rest[:i])
		}
		rest = rest[i+1:]
	}

	version := ""
	if i := strings.Index(rest, "@"); i >= 0 {
		version = rest[i+1:]
		rest = rest[:i]
	}

	if backend == BackendVendor {
		if !nameRE.MatchString(rest) || strings.HasSuffix(rest, ".") {
			return Spec{}, fmt.Errorf("invalid vendor tool %q: want vendor:<name>", rest)
		}
		return Spec{Backend: backend, Repo: strings.ToLower(rest), Version: version}, nil
	}

	owner, repo, ok := strings.Cut(rest, "/")
	if !ok || owner == "" || repo == "" {
		return Spec{}, fmt.Errorf("invalid tool spec %q: want owner/repo", raw)
	}
	if !nameRE.MatchString(owner) {
		return Spec{}, fmt.Errorf("invalid owner %q", owner)
	}
	if !nameRE.MatchString(repo) {
		return Spec{}, fmt.Errorf("invalid repo %q", repo)
	}

	return Spec{Backend: backend, Owner: owner, Repo: repo, Version: version}, nil
}
