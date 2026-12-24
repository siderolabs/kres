// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package common

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/go-github/v93/github"
	"github.com/siderolabs/gen/xslices"
)

// Names of the rulesets managed by kres. Rulesets are matched by name, any other ruleset is left alone.
//
// A release branch might have an additional ruleset with the status checks specific to it, see [releaseBranchRulesetName].
const (
	rulesetMain                  = "kres: main"
	rulesetReleaseBranches       = "kres: release branches"
	rulesetReleaseBranchCreation = "kres: release branch creation"
	rulesetBranchLock            = "kres: branch lock"
	rulesetRenovateBranches      = "kres: renovate branches"
	rulesetReleaseTags           = "kres: release tags"
	rulesetReleaseTagCreation    = "kres: release tag creation"
)

const (
	branchRefPrefix = "refs/heads/"
	tagRefPrefix    = "refs/tags/"

	releaseBranchPrefix  = "release-"
	releaseBranchPattern = releaseBranchPrefix + "*"
	// renovateBranchPattern matches both renovate/foo and renovate/foo/bar.
	renovateBranchPattern = "renovate/**/*"

	// defaultContext is the status check reported by the default CI job, it is expected on every release branch.
	defaultContext = "default"

	// gitHubActionsAppID is the ID of the GitHub Actions app on github.com.
	gitHubActionsAppID int64 = 15368
	// renovateAppID is the ID of the Mend Renovate app on github.com.
	renovateAppID int64 = 2740
)

func releaseBranchRulesetName(branch string) string {
	return "kres: " + branch
}

// setupRulesets protects branches and tags of the repository with the rulesets.
//
// The rulesets replace the classic branch protection, which is removed once the rulesets are in place:
// both are enforced when they overlap, so the branches are never left unprotected.
func (r *Repository) setupRulesets(ctx context.Context, client *github.Client) error {
	sync := &rulesetSync{
		client: client,
		owner:  r.meta.GitHubOrganization,
		repo:   r.meta.GitHubRepository,
		dryRun: r.DryRun,
	}

	if err := sync.load(ctx); err != nil {
		return err
	}

	enforceContexts := r.buildEnforceContexts(nil)

	// When kres runs from a release-* branch, set up only that branch: the configuration on it
	// might be older than the one on main, which owns the rest of the rulesets.
	if strings.HasPrefix(r.meta.CurrentBranch, releaseBranchPrefix) {
		return r.setupCurrentReleaseBranch(ctx, sync, enforceContexts)
	}

	if err := r.setupSharedRulesets(ctx, sync, enforceContexts); err != nil {
		return err
	}

	if client == nil {
		return nil
	}

	if err := r.setupReleaseBranches(ctx, sync, enforceContexts); err != nil {
		return err
	}

	return sync.removeBranchProtection(ctx, func(rule classicProtectionRule) bool {
		if rule.Pattern == r.MainBranch {
			// stricter settings would keep on blocking the direct pushes
			return r.AllowPushesToMain || !rule.stricter()
		}

		return strings.HasPrefix(rule.Pattern, releaseBranchPrefix) && !rule.stricter()
	})
}

func (r *Repository) setupCurrentReleaseBranch(ctx context.Context, sync *rulesetSync, enforceContexts []string) error {
	branch := r.meta.CurrentBranch

	if !sync.exists(rulesetReleaseBranches) {
		if err := sync.ensure(ctx, releaseBranchesRuleset(enforceContexts)); err != nil {
			return err
		}
	}

	if len(enforceContexts) > 0 {
		if err := sync.ensure(ctx, releaseBranchRuleset(branch, actionsChecks(enforceContexts))); err != nil {
			return err
		}
	}

	return sync.removeBranchProtection(ctx, func(rule classicProtectionRule) bool {
		return rule.Pattern == branch && !rule.stricter()
	})
}

// setupSharedRulesets sets up all rulesets which are not specific to a single release branch.
func (r *Repository) setupSharedRulesets(ctx context.Context, sync *rulesetSync, enforceContexts []string) error {
	rulesets := []github.RepositoryRuleset{
		r.mainRuleset(enforceContexts),
		releaseBranchesRuleset(enforceContexts),
		renovateBranchesRuleset(),
	}

	var unwanted []string

	if r.AllowOriginBranches {
		unwanted = append(unwanted, rulesetBranchLock)
	} else {
		rulesets = append(rulesets, r.branchLockRuleset())
	}

	releaseTags := refs(tagRefPrefix, r.ReleaseTags...)

	if len(releaseTags) > 0 {
		rulesets = append(rulesets, newRuleset(rulesetReleaseTags, github.RulesetTargetTag, releaseTags, nil, github.RepositoryRulesetRules{
			Update:         &github.UpdateRuleParameters{},
			Deletion:       &github.EmptyRuleParameters{},
			NonFastForward: &github.EmptyRuleParameters{},
		}))
	} else {
		unwanted = append(unwanted, rulesetReleaseTags)
	}

	if r.ReleaseTeam != "" {
		team, err := sync.teamBypass(ctx, r.ReleaseTeam)
		if err != nil {
			return err
		}

		// The bypass applies only to the ruleset it is defined in, so the release team
		// is still subject to the other rules for the release branches and tags.
		rulesets = append(rulesets, creationRuleset(rulesetReleaseBranchCreation, github.RulesetTargetBranch, refs(branchRefPrefix, releaseBranchPattern), team))

		if len(releaseTags) > 0 {
			rulesets = append(rulesets, creationRuleset(rulesetReleaseTagCreation, github.RulesetTargetTag, releaseTags, team))
		}
	} else {
		unwanted = append(unwanted, rulesetReleaseBranchCreation)
	}

	if r.ReleaseTeam == "" || len(releaseTags) == 0 {
		unwanted = append(unwanted, rulesetReleaseTagCreation)
	}

	for _, ruleset := range rulesets {
		if err := sync.ensure(ctx, ruleset); err != nil {
			return err
		}
	}

	for _, name := range unwanted {
		if err := sync.remove(ctx, name); err != nil {
			return err
		}
	}

	return nil
}

// setupReleaseBranches sets up the status checks of the release branches which have no ruleset yet, e.g., a branch cut from main.
//
// The checks are taken from the classic branch protection of the branch. If it requires none, the branch requires only
// the checks of main which ran on its last commit, as an older branch runs fewer CI jobs.
func (r *Repository) setupReleaseBranches(ctx context.Context, sync *rulesetSync, enforceContexts []string) error {
	for branch, err := range sync.client.Repositories.ListBranchesIter(ctx, sync.owner, sync.repo, &github.BranchListOptions{PerPage: 100}) {
		if err != nil {
			return fmt.Errorf("failed to list branches: %w", err)
		}

		name := branch.GetName()

		if !strings.HasPrefix(name, releaseBranchPrefix) || sync.exists(releaseBranchRulesetName(name)) {
			continue
		}

		checks, err := sync.classicChecks(ctx, name, enforceContexts)
		if err != nil {
			return err
		}

		if len(checks) == 0 {
			if checks, err = sync.reportedChecks(ctx, name, enforceContexts); err != nil {
				return err
			}
		}

		shared := releaseBranchesRuleset(enforceContexts).Rules.RequiredStatusChecks

		// don't create a ruleset if the shared one already requires the same: the number of rulesets is limited
		if !slices.ContainsFunc(checks, func(check *github.RuleStatusCheck) bool {
			return shared == nil || !slices.ContainsFunc(shared.RequiredStatusChecks, func(s *github.RuleStatusCheck) bool {
				return s.Context == check.Context
			})
		}) {
			continue
		}

		if err = sync.ensure(ctx, releaseBranchRuleset(name, checks)); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repository) mainRuleset(enforceContexts []string) github.RepositoryRuleset {
	rules := protectedBranchRules()

	if !r.AllowPushesToMain {
		// Required reviews block direct pushes outright, and required status
		// checks reject any push whose commit doesn't already have them passing,
		// so both have to go for pushes to the branch to be possible.
		rules.PullRequest = pullRequestRule()
		rules.RequiredStatusChecks = statusChecksRule(actionsChecks(enforceContexts))
	}

	return newRuleset(rulesetMain, github.RulesetTargetBranch, refs(branchRefPrefix, r.MainBranch), nil, rules)
}

// branchLockRuleset blocks creating and pushing to any branch which is not covered by the other rulesets.
func (r *Repository) branchLockRuleset() github.RepositoryRuleset {
	exclude := refs(branchRefPrefix, append([]string{r.MainBranch, releaseBranchPattern, renovateBranchPattern}, r.AllowedBranches...)...)

	return newRuleset(rulesetBranchLock, github.RulesetTargetBranch, []string{"~ALL"}, exclude, github.RepositoryRulesetRules{
		Creation: &github.EmptyRuleParameters{},
		Update:   &github.UpdateRuleParameters{},
	})
}

// releaseBranchesRuleset protects all release branches.
//
// It requires only the default check, as the other checks vary between the release branches.
//
// GitHub doesn't apply the pull request rule when a branch is created, so it is the status check, enforced on creation,
// which prevents a release branch from being created with commits which never passed CI.
func releaseBranchesRuleset(enforceContexts []string) github.RepositoryRuleset {
	rules := protectedBranchRules()
	rules.PullRequest = pullRequestRule()

	if slices.Contains(enforceContexts, defaultContext) {
		rules.RequiredStatusChecks = statusChecksRule(actionsChecks([]string{defaultContext}))
	}

	return newRuleset(rulesetReleaseBranches, github.RulesetTargetBranch, refs(branchRefPrefix, releaseBranchPattern), nil, rules)
}

// releaseBranchRuleset requires the status checks specific to the release branch, on top of [releaseBranchesRuleset].
func releaseBranchRuleset(branch string, checks []*github.RuleStatusCheck) github.RepositoryRuleset {
	return newRuleset(releaseBranchRulesetName(branch), github.RulesetTargetBranch, refs(branchRefPrefix, branch), nil, github.RepositoryRulesetRules{
		RequiredStatusChecks: statusChecksRule(checks),
	})
}

// renovateBranchesRuleset allows only the Renovate app to create and to push to its branches.
func renovateBranchesRuleset() github.RepositoryRuleset {
	ruleset := newRuleset(rulesetRenovateBranches, github.RulesetTargetBranch, refs(branchRefPrefix, renovateBranchPattern), nil, github.RepositoryRulesetRules{
		Creation: &github.EmptyRuleParameters{},
		Update:   &github.UpdateRuleParameters{},
	})
	ruleset.BypassActors = []*github.BypassActor{bypassActor(github.BypassActorTypeIntegration, renovateAppID)}

	return ruleset
}

func creationRuleset(name string, target github.RulesetTarget, include []string, bypass *github.BypassActor) github.RepositoryRuleset {
	ruleset := newRuleset(name, target, include, nil, github.RepositoryRulesetRules{
		Creation: &github.EmptyRuleParameters{},
	})
	ruleset.BypassActors = []*github.BypassActor{bypass}

	return ruleset
}

func newRuleset(name string, target github.RulesetTarget, include, exclude []string, rules github.RepositoryRulesetRules) github.RepositoryRuleset {
	if exclude == nil {
		exclude = []string{}
	}

	return github.RepositoryRuleset{
		Name:        name,
		Target:      &target,
		Enforcement: github.RulesetEnforcementActive,
		// nobody is allowed to bypass the rules by default, including the admins
		BypassActors: []*github.BypassActor{},
		Conditions: &github.RepositoryRulesetConditions{
			RefName: &github.RepositoryRulesetRefConditionParameters{
				Include: include,
				Exclude: exclude,
			},
		},
		Rules: &rules,
	}
}

func refs(prefix string, patterns ...string) []string {
	return xslices.Map(patterns, func(pattern string) string { return prefix + pattern })
}

func bypassActor(actorType github.BypassActorType, id int64) *github.BypassActor {
	return &github.BypassActor{
		ActorID:    &id,
		ActorType:  &actorType,
		BypassMode: new(github.BypassModeAlways),
	}
}

func protectedBranchRules() github.RepositoryRulesetRules {
	return github.RepositoryRulesetRules{
		Deletion:              &github.EmptyRuleParameters{},
		NonFastForward:        &github.EmptyRuleParameters{},
		RequiredLinearHistory: &github.EmptyRuleParameters{},
		RequiredSignatures:    &github.EmptyRuleParameters{},
	}
}

// pullRequestRule requires an approved pull request, which can be merged only with a fast-forward push.
//
// A rebase merge is the only allowed method, but GitHub can't sign the rebased commits, so it refuses to do it
// when the signatures are required (see protectedBranchRules). The rebase method still has to be allowed,
// as otherwise GitHub rejects the fast-forward pushes as well.
func pullRequestRule() *github.PullRequestRuleParameters {
	return &github.PullRequestRuleParameters{
		AllowedMergeMethods:          []github.PullRequestMergeMethod{github.PullRequestMergeMethodRebase},
		RequiredApprovingReviewCount: 1,
	}
}

func statusChecksRule(checks []*github.RuleStatusCheck) *github.RequiredStatusChecksRuleParameters {
	if len(checks) == 0 {
		return nil
	}

	return &github.RequiredStatusChecksRuleParameters{
		DoNotEnforceOnCreate:             new(false),
		RequiredStatusChecks:             checks,
		StrictRequiredStatusChecksPolicy: true,
	}
}

// actionsChecks requires the checks to be reported by GitHub Actions, so that they can't be
// satisfied by a commit status set by someone with write access to the repository.
func actionsChecks(contexts []string) []*github.RuleStatusCheck {
	return xslices.Map(contexts, func(c string) *github.RuleStatusCheck {
		return &github.RuleStatusCheck{
			Context:       c,
			IntegrationID: new(gitHubActionsAppID),
		}
	})
}

// rulesetSync applies the rulesets to the repository.
//
// In the dry run mode it only reads the current state (if the client is set), and logs the intended changes.
type rulesetSync struct {
	client   *github.Client
	existing map[string]int64
	owner    string
	repo     string
	dryRun   bool
}

func (s *rulesetSync) load(ctx context.Context) error {
	s.existing = map[string]int64{}

	if s.client == nil {
		return nil
	}

	// a repository can't have more than 75 rulesets, so they always fit into a single page
	rulesets, _, err := s.client.Repositories.GetAllRulesets(ctx, s.owner, s.repo, &github.RepositoryListRulesetsOptions{
		IncludesParents: new(false),
		PerPage:         100,
	})
	if err != nil {
		return fmt.Errorf("failed to list rulesets: %w", err)
	}

	for _, ruleset := range rulesets {
		s.existing[ruleset.Name] = ruleset.GetID()
	}

	return nil
}

func (s *rulesetSync) exists(name string) bool {
	_, ok := s.existing[name]

	return ok
}

// ensure creates the ruleset, or updates it if it doesn't match.
func (s *rulesetSync) ensure(ctx context.Context, ruleset github.RepositoryRuleset) error {
	err := s.apply(ctx, ruleset)

	// GitHub rejects the apps which are not installed in the organization
	if isAppNotInstalled(err) {
		fmt.Printf("ruleset %q: the app is not installed in %s, so nobody is allowed to bypass the ruleset\n", ruleset.Name, s.owner)

		ruleset.BypassActors = []*github.BypassActor{}

		err = s.apply(ctx, ruleset)
	}

	if err != nil {
		return fmt.Errorf("failed to set up ruleset %q: %w", ruleset.Name, err)
	}

	return nil
}

func (s *rulesetSync) apply(ctx context.Context, ruleset github.RepositoryRuleset) error {
	id, exists := s.existing[ruleset.Name]

	if !exists {
		if s.dryRun {
			fmt.Printf("dry-run: would create %s\n", describeRuleset(ruleset))

			return nil
		}

		created, _, err := s.client.Repositories.CreateRuleset(ctx, s.owner, s.repo, ruleset)
		if err != nil {
			return err
		}

		s.existing[ruleset.Name] = created.GetID()

		fmt.Printf("ruleset %q created\n", ruleset.Name)

		return nil
	}

	current, _, err := s.client.Repositories.GetRuleset(ctx, s.owner, s.repo, id, false)
	if err != nil {
		return err
	}

	keepUnmanagedSettings(&ruleset, current)

	matches, err := rulesetsMatch(ruleset, *current)
	if err != nil {
		return err
	}

	if matches {
		return nil
	}

	if s.dryRun {
		fmt.Printf("dry-run: would update %s\n", describeRuleset(ruleset))

		return nil
	}

	if _, _, err = s.client.Repositories.UpdateRuleset(ctx, s.owner, s.repo, id, ruleset); err != nil {
		return err
	}

	fmt.Printf("ruleset %q updated\n", ruleset.Name)

	return nil
}

// remove deletes the ruleset if it exists.
func (s *rulesetSync) remove(ctx context.Context, name string) error {
	id, exists := s.existing[name]
	if !exists {
		return nil
	}

	if s.dryRun {
		fmt.Printf("dry-run: would remove ruleset %q\n", name)

		return nil
	}

	if _, err := s.client.Repositories.DeleteRuleset(ctx, s.owner, s.repo, id); err != nil {
		return fmt.Errorf("failed to remove ruleset %q: %w", name, err)
	}

	delete(s.existing, name)

	fmt.Printf("ruleset %q removed\n", name)

	return nil
}

func (s *rulesetSync) teamBypass(ctx context.Context, slug string) (*github.BypassActor, error) {
	if s.client == nil {
		return bypassActor(github.BypassActorTypeTeam, 0), nil
	}

	team, _, err := s.client.Teams.GetTeamBySlug(ctx, s.owner, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to find release team %q (the token might need the read:org scope): %w", slug, err)
	}

	return bypassActor(github.BypassActorTypeTeam, team.GetID()), nil
}

// classicChecks returns the status checks required by the classic branch protection.
func (s *rulesetSync) classicChecks(ctx context.Context, branch string, enforceContexts []string) ([]*github.RuleStatusCheck, error) {
	protection, resp, err := s.client.Repositories.GetBranchProtection(ctx, s.owner, s.repo, branch)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound {
			return nil, nil
		}

		return nil, fmt.Errorf("failed to get branch protection for %s: %w", branch, err)
	}

	return xslices.Map(protection.GetRequiredStatusChecks().GetChecks(), func(check *github.RequiredStatusCheck) *github.RuleStatusCheck {
		result := &github.RuleStatusCheck{Context: check.Context}

		switch {
		case check.GetAppID() > 0:
			result.IntegrationID = check.AppID
		case slices.Contains(enforceContexts, check.Context):
			result.IntegrationID = new(gitHubActionsAppID)
		}

		return result
	}), nil
}

// reportedChecks returns the checks which ran on the last commit of the branch.
func (s *rulesetSync) reportedChecks(ctx context.Context, branch string, enforceContexts []string) ([]*github.RuleStatusCheck, error) {
	reported := map[string]struct{}{}

	for run, err := range s.client.Checks.ListCheckRunsForRefIter(ctx, s.owner, s.repo, branch, &github.ListCheckRunsOptions{
		AppID:   new(gitHubActionsAppID),
		PerPage: 100,
	}) {
		if err != nil {
			return nil, fmt.Errorf("failed to list check runs for %s: %w", branch, err)
		}

		reported[run.GetName()] = struct{}{}
	}

	return actionsChecks(xslices.Filter(enforceContexts, func(c string) bool {
		_, ok := reported[c]

		return ok
	})), nil
}

// classicProtectionRule is a classic branch protection rule.
type classicProtectionRule struct {
	ID                           string `json:"id"`
	Pattern                      string `json:"pattern"`
	RequiredApprovingReviewCount int    `json:"requiredApprovingReviewCount"`
	RequiresCodeOwnerReviews     bool   `json:"requiresCodeOwnerReviews"`
	RequireLastPushApproval      bool   `json:"requireLastPushApproval"`
	RequiresConversationResolved bool   `json:"requiresConversationResolution"`
	RequiresDeployments          bool   `json:"requiresDeployments"`
	RestrictsPushes              bool   `json:"restrictsPushes"`
	LockBranch                   bool   `json:"lockBranch"`
}

// stricter reports whether the rule has settings which the rulesets don't enforce.
func (rule classicProtectionRule) stricter() bool {
	return rule.RequiredApprovingReviewCount > 1 ||
		rule.RequiresCodeOwnerReviews ||
		rule.RequireLastPushApproval ||
		rule.RequiresConversationResolved ||
		rule.RequiresDeployments ||
		rule.RestrictsPushes ||
		rule.LockBranch
}

const listProtectionRulesQuery = `query($owner: String!, $repo: String!) {
  repository(owner: $owner, name: $repo) {
    branchProtectionRules(first: 100) {
      nodes {
        id
        pattern
        requiredApprovingReviewCount
        requiresCodeOwnerReviews
        requireLastPushApproval
        requiresConversationResolution
        requiresDeployments
        restrictsPushes
        lockBranch
      }
    }
  }
}`

const deleteProtectionRuleMutation = `mutation($id: ID!) {
  deleteBranchProtectionRule(input: {branchProtectionRuleId: $id}) {
    clientMutationId
  }
}`

// removeBranchProtection removes the classic branch protection rules replaced by the rulesets.
//
// It uses the GraphQL API, as the rules with a wildcard pattern are not available in the REST API.
func (s *rulesetSync) removeBranchProtection(ctx context.Context, replaced func(classicProtectionRule) bool) error {
	if s.client == nil {
		return nil
	}

	var result struct {
		Repository struct {
			BranchProtectionRules struct {
				Nodes []classicProtectionRule `json:"nodes"`
			} `json:"branchProtectionRules"`
		} `json:"repository"`
	}

	if err := s.graphQL(ctx, listProtectionRulesQuery, map[string]string{"owner": s.owner, "repo": s.repo}, &result); err != nil {
		return fmt.Errorf("failed to list branch protection rules: %w", err)
	}

	for _, rule := range result.Repository.BranchProtectionRules.Nodes {
		if !replaced(rule) {
			if rule.stricter() {
				fmt.Printf("branch protection for %s has settings not covered by the rulesets, keeping it\n", rule.Pattern)
			}

			continue
		}

		if s.dryRun {
			fmt.Printf("dry-run: would remove branch protection for %s\n", rule.Pattern)

			continue
		}

		if err := s.graphQL(ctx, deleteProtectionRuleMutation, map[string]string{"id": rule.ID}, nil); err != nil {
			return fmt.Errorf("failed to remove branch protection for %s: %w", rule.Pattern, err)
		}

		fmt.Printf("branch protection for %s removed, replaced by rulesets\n", rule.Pattern)
	}

	return nil
}

func (s *rulesetSync) graphQL(ctx context.Context, query string, variables map[string]string, data any) error {
	req, err := s.client.NewRequest(ctx, http.MethodPost, "graphql", map[string]any{
		"query":     query,
		"variables": variables,
	})
	if err != nil {
		return err
	}

	var response struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}

	if _, err = s.client.Do(req, &response); err != nil {
		return err
	}

	// GraphQL API reports errors with 200 OK
	if len(response.Errors) > 0 {
		return errors.New(response.Errors[0].Message)
	}

	if data == nil {
		return nil
	}

	return json.Unmarshal(response.Data, data)
}

func isAppNotInstalled(err error) bool {
	errorResponse, ok := errors.AsType[*github.ErrorResponse](err)
	if !ok || errorResponse.Response == nil || errorResponse.Response.StatusCode != http.StatusUnprocessableEntity {
		return false
	}

	return slices.ContainsFunc(errorResponse.Errors, func(e github.Error) bool {
		return strings.Contains(e.Message, "integration must be part of")
	})
}

// keepUnmanagedSettings carries over the pull request settings which are not managed by kres.
//
// GitHub always returns them, so they should be ignored while comparing the rulesets.
func keepUnmanagedSettings(ruleset, current *github.RepositoryRuleset) {
	if ruleset.Rules.PullRequest == nil || current.Rules == nil || current.Rules.PullRequest == nil {
		return
	}

	ruleset.Rules.PullRequest.DismissalRestriction = current.Rules.PullRequest.DismissalRestriction
	ruleset.Rules.PullRequest.RequiredReviewers = current.Rules.PullRequest.RequiredReviewers
}

func rulesetsMatch(a, b github.RepositoryRuleset) (bool, error) {
	aKey, err := rulesetKey(a)
	if err != nil {
		return false, err
	}

	bKey, err := rulesetKey(b)
	if err != nil {
		return false, err
	}

	return aKey == bKey, nil
}

// rulesetKey returns the part of the ruleset managed by kres in a form which can be compared.
func rulesetKey(ruleset github.RepositoryRuleset) (string, error) {
	var key struct { //nolint:govet
		Target      github.RulesetTarget
		Enforcement github.RulesetEnforcement
		Include     []string
		Exclude     []string
		Bypass      []string
		Rules       github.RepositoryRulesetRules
	}

	key.Enforcement = ruleset.Enforcement

	if ruleset.Target != nil {
		key.Target = *ruleset.Target
	}

	if ruleset.Conditions != nil && ruleset.Conditions.RefName != nil {
		key.Include = slices.Sorted(slices.Values(ruleset.Conditions.RefName.Include))
		key.Exclude = slices.Sorted(slices.Values(ruleset.Conditions.RefName.Exclude))
	}

	for _, actor := range ruleset.BypassActors {
		var (
			actorType github.BypassActorType
			mode      github.BypassMode
		)

		if actor.ActorType != nil {
			actorType = *actor.ActorType
		}

		if actor.BypassMode != nil {
			mode = *actor.BypassMode
		}

		key.Bypass = append(key.Bypass, fmt.Sprintf("%s/%d/%s", actorType, actor.GetActorID(), mode))
	}

	slices.Sort(key.Bypass)

	if ruleset.Rules != nil {
		key.Rules = *ruleset.Rules
	}

	if key.Rules.RequiredStatusChecks != nil {
		// copy, so that the original ruleset is not modified
		statusChecks := *key.Rules.RequiredStatusChecks
		statusChecks.DoNotEnforceOnCreate = new(statusChecks.GetDoNotEnforceOnCreate())
		statusChecks.RequiredStatusChecks = slices.SortedFunc(slices.Values(statusChecks.RequiredStatusChecks), func(a, b *github.RuleStatusCheck) int {
			return cmp.Compare(a.Context, b.Context)
		})
		key.Rules.RequiredStatusChecks = &statusChecks
	}

	out, err := json.Marshal(key)

	return string(out), err
}

func describeRuleset(ruleset github.RepositoryRuleset) string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "ruleset %q for %s", ruleset.Name, strings.Join(ruleset.Conditions.RefName.Include, ", "))

	if exclude := ruleset.Conditions.RefName.Exclude; len(exclude) > 0 {
		fmt.Fprintf(&sb, " except %s", strings.Join(exclude, ", "))
	}

	rules := ruleset.Rules

	for _, rule := range []struct {
		description string
		enabled     bool
	}{
		{"block creation", rules.Creation != nil},
		{"block updates", rules.Update != nil},
		{"block deletion", rules.Deletion != nil},
		{"block force pushes", rules.NonFastForward != nil},
		{"require linear history", rules.RequiredLinearHistory != nil},
		{"require signatures", rules.RequiredSignatures != nil},
		{"require an approved pull request", rules.PullRequest != nil},
		{"block squash merges and merge commits", rules.PullRequest != nil},
	} {
		if rule.enabled {
			fmt.Fprintf(&sb, "\n  - %s", rule.description)
		}
	}

	if rules.RequiredStatusChecks != nil {
		contexts := xslices.Map(rules.RequiredStatusChecks.RequiredStatusChecks, func(c *github.RuleStatusCheck) string { return c.Context })

		fmt.Fprintf(&sb, "\n  - require %d status checks: %s", len(contexts), strings.Join(contexts, ", "))
	}

	for _, actor := range ruleset.BypassActors {
		fmt.Fprintf(&sb, "\n  - can be bypassed by %s %d", *actor.ActorType, actor.GetActorID())
	}

	return sb.String()
}
