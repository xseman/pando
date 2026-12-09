package git

import (
	"os/exec"
	"strings"
)

// HasGH reports whether gh is installed: it stands in for VS Code's GitHub
// extension, the publisher offered when a repository has no remote.
func HasGH() bool { _, err := exec.LookPath("gh"); return err == nil }

// GHLogin is the gh user, "" when it is not signed in.
func GHLogin() string {
	out, _ := exec.Command("gh", "api", "user", "--jq", ".login").Output()
	return strings.TrimSpace(string(out))
}

// PublishGitHub creates the repository name on GitHub with gh, adds it as
// origin and pushes the current branch, the GitHub extension's Publish to
// GitHub.
func PublishGitHub(root, name string, private bool) error {
	vis := "--public"
	if private {
		vis = "--private"
	}

	args := []string{"repo", "create", name, vis, "--source", root, "--remote", "origin", "--push"}

	out, err := exec.Command("gh", args...).CombinedOutput()
	if err != nil {
		return newError(args, string(out), nil, err)
	}

	return nil
}
