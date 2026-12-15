package gh

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dector/kdly"
	"github.com/dector/oir/internal/config"
)

func tokenPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings", "github.kdl"), nil
}

// SaveToken atomically replaces the GitHub settings file with a private file.
func SaveToken(input string) (string, error) {
	token := strings.TrimSpace(input)
	if !validToken(token) {
		return "", errors.New("GitHub token must not be empty or contain spaces or control characters")
	}
	path, err := tokenPath()
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".github-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())

	// For printable ASCII, Go's quoted strings use KDL-compatible escapes.
	_, writeErr := fmt.Fprintf(tmp, "token %q\n", token)
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

func configuredToken() (string, error) {
	for _, key := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if token := strings.TrimSpace(os.Getenv(key)); token != "" {
			return token, nil
		}
	}

	path, err := tokenPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// Never print parser diagnostics: they could include the token itself.
	invalid := fmt.Errorf("invalid GitHub settings in %s: expected one token string; rerun oir +setup github", path)
	doc, err := kdly.Parse(string(data))
	if err != nil || len(doc.Nodes) != 1 {
		return "", invalid
	}
	n := doc.Nodes[0]
	if n.Name != "token" || n.TypeAnnotation != "" || len(n.Arguments) != 1 || len(n.Properties) != 0 || len(n.Children) != 0 {
		return "", invalid
	}
	v := n.Arguments[0]
	if v.Type != kdly.ValueTypeString || v.TypeAnnotation != "" || !validToken(v.Value) {
		return "", invalid
	}
	return v.Value, nil
}

func validToken(token string) bool {
	return token != "" && !strings.ContainsFunc(token, func(r rune) bool {
		return r <= ' ' || r > '~'
	})
}
