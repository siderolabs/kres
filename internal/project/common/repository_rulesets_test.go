// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package common_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/kres/internal/project/common"
	"github.com/siderolabs/kres/internal/project/meta"
)

const (
	actionsAppID  = 15368
	renovateAppID = 2740
)

// fakeGitHub implements the part of GitHub API used to set up the repository.
type fakeGitHub struct {
	rulesets map[int64]*github.RepositoryRuleset
	// classic maps the patterns of the classic protection rules to the additional GraphQL fields.
	classic map[string]map[string]any
	// classicChecks maps the branches to the checks required by the classic protection.
	classicChecks map[string][]map[string]any
	// reported maps the branches to the names of the check runs.
	reported map[string][]string
	// settings are the merge methods enabled in the repository settings.
	settings map[string]bool
	branches []string
	writes   []string

	nextID            int64
	renovateInstalled bool

	mu sync.Mutex
}

func newFakeGitHub() *fakeGitHub {
	return &fakeGitHub{
		rulesets:          map[int64]*github.RepositoryRuleset{},
		classic:           map[string]map[string]any{},
		settings:          map[string]bool{"allow_merge_commit": false, "allow_squash_merge": false, "allow_rebase_merge": true},
		renovateInstalled: true,
	}
}

func (f *fakeGitHub) client(t *testing.T) *github.Client {
	t.Helper()

	reply := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)

		assert.NoError(t, json.NewEncoder(w).Encode(v))
	}

	notFound := func(w http.ResponseWriter) { reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"}) }

	saveRuleset := func(w http.ResponseWriter, req *http.Request, id int64) {
		var ruleset github.RepositoryRuleset

		if !assert.NoError(t, json.NewDecoder(req.Body).Decode(&ruleset)) {
			return
		}

		for _, actor := range ruleset.BypassActors {
			if actor.GetActorID() == renovateAppID && !f.renovateInstalled {
				reply(w, http.StatusUnprocessableEntity, map[string]any{
					"message": "Validation Failed",
					"errors":  []string{"Actor Renovate integration must be part of the ruleset source or owner organization"},
				})

				return
			}
		}

		if ruleset.Rules.PullRequest != nil && ruleset.Rules.PullRequest.AllowedMergeMethods == nil {
			// GitHub fills in the defaults
			ruleset.Rules.PullRequest.AllowedMergeMethods = []github.PullRequestMergeMethod{"merge", "squash", "rebase"}
		}

		ruleset.ID = &id
		f.rulesets[id] = &ruleset
		f.writes = append(f.writes, req.Method+" "+ruleset.Name)

		reply(w, http.StatusOK, ruleset)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /repos/org/repo", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, f.settings) })
	mux.HandleFunc("PATCH /repos/org/repo", func(w http.ResponseWriter, req *http.Request) {
		// fails if anything but the merge methods is changed
		changes := map[string]bool{}

		assert.NoError(t, json.NewDecoder(req.Body).Decode(&changes))

		maps.Copy(f.settings, changes)
		f.writes = append(f.writes, "PATCH settings")

		reply(w, http.StatusOK, f.settings)
	})
	mux.HandleFunc("GET /repos/org/repo/rulesets", func(w http.ResponseWriter, _ *http.Request) {
		list := make([]map[string]any, 0, len(f.rulesets))

		for id, ruleset := range f.rulesets {
			list = append(list, map[string]any{"id": id, "name": ruleset.Name})
		}

		reply(w, http.StatusOK, list)
	})
	mux.HandleFunc("POST /repos/org/repo/rulesets", func(w http.ResponseWriter, req *http.Request) {
		f.nextID++

		saveRuleset(w, req, f.nextID)
	})
	mux.HandleFunc("/repos/org/repo/rulesets/{id}", func(w http.ResponseWriter, req *http.Request) {
		id, err := strconv.ParseInt(req.PathValue("id"), 10, 64)
		assert.NoError(t, err)

		switch req.Method {
		case http.MethodGet:
			reply(w, http.StatusOK, f.rulesets[id])
		case http.MethodPut:
			saveRuleset(w, req, id)
		case http.MethodDelete:
			f.writes = append(f.writes, "DELETE "+f.rulesets[id].Name)
			delete(f.rulesets, id)

			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /repos/org/repo/branches", func(w http.ResponseWriter, _ *http.Request) {
		list := make([]map[string]any, 0, len(f.branches))

		for _, name := range f.branches {
			list = append(list, map[string]any{"name": name})
		}

		reply(w, http.StatusOK, list)
	})
	mux.HandleFunc("GET /repos/org/repo/branches/{branch}/protection", func(w http.ResponseWriter, req *http.Request) {
		checks, ok := f.classicChecks[req.PathValue("branch")]
		if !ok {
			notFound(w)

			return
		}

		reply(w, http.StatusOK, map[string]any{"required_status_checks": map[string]any{"strict": true, "checks": checks}})
	})
	mux.HandleFunc("GET /repos/org/repo/commits/{ref}/check-runs", func(w http.ResponseWriter, req *http.Request) {
		names := f.reported[req.PathValue("ref")]
		runs := make([]map[string]any, 0, len(names))

		for _, name := range names {
			runs = append(runs, map[string]any{"name": name})
		}

		reply(w, http.StatusOK, map[string]any{"total_count": len(runs), "check_runs": runs})
	})
	mux.HandleFunc("GET /orgs/org/teams/{slug}", func(w http.ResponseWriter, req *http.Request) {
		if req.PathValue("slug") != "releasers" {
			notFound(w)

			return
		}

		reply(w, http.StatusOK, map[string]any{"id": 42})
	})
	mux.HandleFunc("POST /graphql", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Variables map[string]string `json:"variables"`
			Query     string            `json:"query"`
		}

		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		if strings.HasPrefix(body.Query, "mutation") {
			f.writes = append(f.writes, "DELETE classic "+body.Variables["id"])
			delete(f.classic, body.Variables["id"])

			reply(w, http.StatusOK, map[string]any{"data": map[string]any{}})

			return
		}

		nodes := []map[string]any{}

		for pattern, fields := range f.classic {
			node := map[string]any{"id": pattern, "pattern": pattern, "requiredApprovingReviewCount": 1}
			maps.Copy(node, fields)

			nodes = append(nodes, node)
		}

		reply(w, http.StatusOK, map[string]any{
			"data": map[string]any{"repository": map[string]any{"branchProtectionRules": map[string]any{"nodes": nodes}}},
		})
	})
	mux.HandleFunc("GET /repos/org/repo/collaborators", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, []any{}) })
	mux.HandleFunc("GET /repos/org/repo/invitations", func(w http.ResponseWriter, _ *http.Request) { reply(w, http.StatusOK, []any{}) })
	mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		assert.Fail(t, "unexpected request", "%s %s", req.Method, req.URL)

		notFound(w)
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()

		mux.ServeHTTP(w, req)
	}))
	t.Cleanup(server.Close)

	client, err := github.NewClient(github.WithURLs(new(server.URL+"/"), nil))
	require.NoError(t, err)

	return client
}

func (f *fakeGitHub) names() []string {
	names := make([]string, 0, len(f.rulesets))

	for _, ruleset := range f.rulesets {
		names = append(names, ruleset.Name)
	}

	slices.Sort(names)

	return names
}

func (f *fakeGitHub) ruleset(t *testing.T, name string) *github.RepositoryRuleset {
	t.Helper()

	for _, ruleset := range f.rulesets {
		if ruleset.Name == name {
			return ruleset
		}
	}

	require.Fail(t, "ruleset not found", name)

	return nil
}

func (f *fakeGitHub) takeWrites() []string {
	writes := f.writes
	f.writes = nil

	return writes
}

func newRulesetRepository(branch string) *common.Repository {
	repo := common.NewRepository(&meta.Options{
		GitHubOrganization:    "org",
		GitHubRepository:      "repo",
		MainBranch:            "main",
		CurrentBranch:         branch,
		ExtraEnforcedContexts: []string{"lint"},
	})
	repo.EnableImmutableReleases = false
	repo.ConformWebhookURL = ""

	return repo
}

// checkNames returns the required checks as name@app.
func checkNames(ruleset *github.RepositoryRuleset) []string {
	var names []string

	if ruleset.Rules.RequiredStatusChecks == nil {
		return nil
	}

	for _, check := range ruleset.Rules.RequiredStatusChecks.RequiredStatusChecks {
		names = append(names, fmt.Sprintf("%s@%d", check.Context, check.GetIntegrationID()))
	}

	return names
}

func TestRepositoryRulesets(t *testing.T) {
	gh := newFakeGitHub()
	client := gh.client(t)
	repo := newRulesetRepository("feat/something")

	require.NoError(t, repo.CompileGitHub(client))

	assert.Equal(t, []string{
		"kres: branch lock",
		"kres: main",
		"kres: release branches",
		"kres: release tags",
		"kres: renovate branches",
	}, gh.names())

	main := gh.ruleset(t, "kres: main")
	assert.Equal(t, []string{"refs/heads/main"}, main.Conditions.RefName.Include)
	assert.Equal(t, github.RulesetEnforcementActive, main.Enforcement)
	assert.Empty(t, main.BypassActors)
	assert.NotNil(t, main.Rules.Deletion)
	assert.NotNil(t, main.Rules.NonFastForward)
	assert.NotNil(t, main.Rules.RequiredLinearHistory)
	assert.NotNil(t, main.Rules.RequiredSignatures)
	assert.Equal(t, 1, main.Rules.PullRequest.RequiredApprovingReviewCount)
	assert.False(t, main.Rules.PullRequest.DismissStaleReviewsOnPush, "approvals should survive new pushes")
	assert.Equal(t, []github.PullRequestMergeMethod{github.PullRequestMergeMethodRebase}, main.Rules.PullRequest.AllowedMergeMethods)
	assert.Equal(t, []string{"conform@15368", "default@15368", "lint@15368"}, checkNames(main))

	release := gh.ruleset(t, "kres: release branches")
	assert.Equal(t, []string{"refs/heads/release-*"}, release.Conditions.RefName.Include)
	assert.Equal(t, []string{"default@15368"}, checkNames(release))
	assert.False(t, *release.Rules.RequiredStatusChecks.DoNotEnforceOnCreate, "the check should be enforced when the branch is created")
	assert.NotNil(t, release.Rules.RequiredSignatures, "GitHub refuses rebase merges only when the signatures are required")
	assert.Equal(t, []github.PullRequestMergeMethod{github.PullRequestMergeMethodRebase}, release.Rules.PullRequest.AllowedMergeMethods)

	lock := gh.ruleset(t, "kres: branch lock")
	assert.Equal(t, []string{"~ALL"}, lock.Conditions.RefName.Include)
	assert.Equal(t, []string{"refs/heads/main", "refs/heads/release-*", "refs/heads/renovate/**/*"}, lock.Conditions.RefName.Exclude)
	assert.NotNil(t, lock.Rules.Creation)
	assert.NotNil(t, lock.Rules.Update)
	assert.Empty(t, lock.BypassActors)

	renovate := gh.ruleset(t, "kres: renovate branches")
	require.Len(t, renovate.BypassActors, 1)
	assert.EqualValues(t, renovateAppID, renovate.BypassActors[0].GetActorID())
	assert.Equal(t, github.BypassActorTypeIntegration, *renovate.BypassActors[0].ActorType)

	tags := gh.ruleset(t, "kres: release tags")
	assert.Equal(t, github.RulesetTargetTag, *tags.Target)
	assert.Equal(t, []string{"refs/tags/v*", "refs/tags/pkg/*/v*"}, tags.Conditions.RefName.Include)
	assert.NotNil(t, tags.Rules.Update)
	assert.NotNil(t, tags.Rules.Deletion)
	assert.Nil(t, tags.Rules.Creation, "anyone with write access can create tags without a release team")

	// second run is a no-op
	gh.takeWrites()
	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.takeWrites())

	// manual changes are reverted
	lock.Enforcement = github.RulesetEnforcementDisabled

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{"PUT kres: branch lock"}, gh.takeWrites())

	main = gh.ruleset(t, "kres: main")
	main.Rules.PullRequest.AllowedMergeMethods = append(main.Rules.PullRequest.AllowedMergeMethods, github.PullRequestMergeMethodSquash)

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{"PUT kres: main"}, gh.takeWrites())
}

func TestRepositoryMergeMethods(t *testing.T) {
	gh := newFakeGitHub()
	client := gh.client(t)
	repo := newRulesetRepository("main")

	require.NoError(t, repo.CompileGitHub(client))
	assert.NotContains(t, gh.takeWrites(), "PATCH settings")

	for _, settings := range []map[string]bool{
		{"allow_merge_commit": true, "allow_squash_merge": true, "allow_rebase_merge": true},
		{"allow_merge_commit": false, "allow_squash_merge": true, "allow_rebase_merge": false},
	} {
		gh.settings = settings

		repo.DryRun = true

		require.NoError(t, repo.CompileGitHub(client))
		assert.Empty(t, gh.takeWrites())

		repo.DryRun = false

		require.NoError(t, repo.CompileGitHub(client))
		assert.Equal(t, []string{"PATCH settings"}, gh.takeWrites())
		assert.Equal(t, map[string]bool{"allow_merge_commit": false, "allow_squash_merge": false, "allow_rebase_merge": true}, gh.settings)

		require.NoError(t, repo.CompileGitHub(client))
		assert.Empty(t, gh.takeWrites())
	}
}

func TestRepositoryRulesetsOptions(t *testing.T) {
	gh := newFakeGitHub()
	client := gh.client(t)

	// not managed by kres
	gh.nextID++
	gh.rulesets[gh.nextID] = &github.RepositoryRuleset{Name: "custom"}

	require.NoError(t, newRulesetRepository("main").CompileGitHub(client))
	gh.takeWrites()

	repo := newRulesetRepository("main")
	repo.AllowOriginBranches = true
	repo.AllowPushesToMain = true
	repo.ReleaseTeam = "releasers"

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{
		"PUT kres: main",
		"POST kres: release branch creation",
		"POST kres: release tag creation",
		"DELETE kres: branch lock",
	}, gh.takeWrites())

	main := gh.ruleset(t, "kres: main")
	assert.Nil(t, main.Rules.PullRequest)
	assert.Nil(t, main.Rules.RequiredStatusChecks)
	assert.NotNil(t, main.Rules.RequiredSignatures)

	for name, target := range map[string]github.RulesetTarget{
		"kres: release branch creation": github.RulesetTargetBranch,
		"kres: release tag creation":    github.RulesetTargetTag,
	} {
		creation := gh.ruleset(t, name)
		assert.Equal(t, target, *creation.Target)
		assert.NotNil(t, creation.Rules.Creation)
		require.Len(t, creation.BypassActors, 1)
		assert.EqualValues(t, 42, creation.BypassActors[0].GetActorID())
		assert.Equal(t, github.BypassActorTypeTeam, *creation.BypassActors[0].ActorType)
	}

	assert.Empty(t, gh.ruleset(t, "kres: release branches").BypassActors, "the release team should not bypass the checks")

	repo = newRulesetRepository("main")
	repo.AllowedBranches = []string{"gh-pages"}
	repo.ReleaseTags = nil

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{"custom", "kres: branch lock", "kres: main", "kres: release branches", "kres: renovate branches"}, gh.names())
	assert.Contains(t, gh.ruleset(t, "kres: branch lock").Conditions.RefName.Exclude, "refs/heads/gh-pages")

	repo = newRulesetRepository("main")
	repo.ReleaseTeam = "missing"

	require.ErrorContains(t, repo.CompileGitHub(client), `failed to find release team "missing"`)
}

func TestRepositoryRulesetsMigration(t *testing.T) {
	gh := newFakeGitHub()
	client := gh.client(t)

	gh.branches = []string{"main", "release-1.0", "release-1.1", "release-1.2", "release-1.3", "stray"}
	gh.classic = map[string]map[string]any{
		"main":        nil,
		"release-*":   nil,
		"release-1.1": nil,
		"release-1.3": {"requiredApprovingReviewCount": 2},
		"stray":       nil,
	}
	gh.classicChecks = map[string][]map[string]any{
		"release-1.0": {},
		"release-1.1": {{"context": "default", "app_id": actionsAppID}, {"context": "lint"}, {"context": "external"}},
		"release-1.2": {},
	}
	gh.reported = map[string][]string{
		"release-1.0": {"default", "removed-job"},
		"release-1.2": {"default", "lint", "removed-job"},
	}

	repo := newRulesetRepository("main")

	repo.DryRun = true

	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.takeWrites())

	repo.DryRun = false

	require.NoError(t, repo.CompileGitHub(client))

	assert.NotContains(t, gh.names(), "kres: release-1.0", "default is already required by the shared ruleset")
	assert.NotContains(t, gh.names(), "kres: stray")
	assert.Equal(t, []string{"default@15368", "lint@15368", "external@0"}, checkNames(gh.ruleset(t, "kres: release-1.1")))
	assert.Equal(t, []string{"default@15368", "lint@15368"}, checkNames(gh.ruleset(t, "kres: release-1.2")))

	// the rule which is stricter than the rulesets is kept
	assert.ElementsMatch(t, []string{"release-1.3", "stray"}, slices.Collect(maps.Keys(gh.classic)))

	// the classic protection is removed only when all rulesets are in place
	writes := gh.takeWrites()
	firstRemoval := slices.IndexFunc(writes, func(s string) bool { return strings.HasPrefix(s, "DELETE classic") })
	lastRuleset := len(writes) - 1 - 3

	assert.Equal(t, lastRuleset+1, firstRemoval)

	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.takeWrites())
}

func TestRepositoryRulesetsReleaseBranch(t *testing.T) {
	gh := newFakeGitHub()
	client := gh.client(t)

	gh.classic = map[string]map[string]any{"main": nil, "release-1.0": nil}

	repo := newRulesetRepository("release-1.0")

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{
		"POST kres: release branches",
		"POST kres: release-1.0",
		"DELETE classic release-1.0",
	}, gh.takeWrites())

	ruleset := gh.ruleset(t, "kres: release-1.0")
	assert.Equal(t, []string{"refs/heads/release-1.0"}, ruleset.Conditions.RefName.Include)
	assert.Equal(t, []string{"conform@15368", "default@15368", "lint@15368"}, checkNames(ruleset))

	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.takeWrites())
}

func TestRepositoryRulesetsRenovateNotInstalled(t *testing.T) {
	gh := newFakeGitHub()
	gh.renovateInstalled = false

	client := gh.client(t)
	repo := newRulesetRepository("main")

	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.ruleset(t, "kres: renovate branches").BypassActors)

	gh.takeWrites()
	require.NoError(t, repo.CompileGitHub(client))
	assert.Empty(t, gh.takeWrites())

	gh.renovateInstalled = true

	require.NoError(t, repo.CompileGitHub(client))
	assert.Equal(t, []string{"PUT kres: renovate branches"}, gh.takeWrites())
	assert.Len(t, gh.ruleset(t, "kres: renovate branches").BypassActors, 1)
}

func TestRepositoryRulesetsDryRunWithoutClient(t *testing.T) {
	repo := newRulesetRepository("main")
	repo.DryRun = true
	repo.ReleaseTeam = "releasers"

	require.NoError(t, repo.CompileGitHub(nil))
}
