package cmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/dector/oir/internal/gh"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"
)

const newGitHubTokenURL = "https://github.com/settings/personal-access-tokens/new"

func newSetupCommand() *cli.Command {
	return &cli.Command{
		Name:  "+setup",
		Usage: "Configure Oir",
		Commands: []*cli.Command{{
			Name:      "github",
			Usage:     "Set up a GitHub API token for public releases",
			UsageText: "oir +setup github",
			Action:    runSetupGitHub,
		}},
	}
}

func runSetupGitHub(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 0 {
		return fmt.Errorf("oir +setup github does not take arguments")
	}
	in, ok := cmd.Reader.(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) {
		return fmt.Errorf("oir +setup github needs an interactive terminal; do not pass your token as an argument")
	}
	link := newGitHubTokenURL
	if out, ok := cmd.Writer.(*os.File); ok && term.IsTerminal(int(out.Fd())) {
		link = "\x1b]8;;" + link + "\x1b\\" + link + "\x1b]8;;\x1b\\"
	}
	fmt.Fprintf(cmd.Writer, "1. Create a fine-grained GitHub token: %s\n", link)
	fmt.Fprintln(cmd.Writer, `2. Give it a name and expiration, select "Public repositories", and leave extra permissions unset.`)
	fmt.Fprintln(cmd.Writer, "3. Generate the token and copy it.")
	if _, err := io.WriteString(cmd.Writer, "Paste your GitHub token (hidden): "); err != nil {
		return err
	}
	token, err := term.ReadPassword(int(in.Fd()))
	fmt.Fprintln(cmd.Writer)
	if err != nil {
		return fmt.Errorf("read GitHub token: %w", err)
	}
	defer clear(token)
	path, err := gh.SaveToken(string(token))
	if err != nil {
		return fmt.Errorf("save GitHub token: %w", err)
	}
	fmt.Fprintf(cmd.Writer, "Saved GitHub token to %s.\n", path)
	return nil
}
