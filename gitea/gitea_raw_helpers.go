package gitea

import (
	"fmt"
	"net/url"
	"strings"
)

// Helpers shared by the resources that talk to endpoints the SDK has no
// bindings for (see GiteaClient.rawJSON).

// isRawNotFound reports whether err came from a rawJSON call that got a 404.
func isRawNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "status 404")
}

// esc path-escapes a single URL path segment.
func esc(s string) string {
	return url.PathEscape(s)
}

// repoPath returns the /repos/{owner}/{repo} prefix with both segments escaped.
func repoPath(owner, repo string) string {
	return fmt.Sprintf("/repos/%s/%s", esc(owner), esc(repo))
}

// projectBasePath returns the API prefix holding the projects of a scope.
// Projects exist for the authenticated user, an organisation, or a repository.
func projectBasePath(cfg actionScopeConfig) (string, error) {
	switch cfg.Scope {
	case actionScopeUser:
		return "/user/projects", nil
	case actionScopeOrg:
		return fmt.Sprintf("/orgs/%s/projects", esc(cfg.Org)), nil
	case actionScopeRepo:
		return repoPath(cfg.Owner, cfg.Repo) + "/projects", nil
	}
	return "", fmt.Errorf("scope %q does not support projects, expected user, org or repo", cfg.Scope)
}
