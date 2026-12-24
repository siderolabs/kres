# Kres

Kres is a tool to automate generation of build instructions based on project structure.

Go, JavaScript (in `frontend/`), Rust and Pkgfile-based projects are supported.
Kres is opinionated, that's by design.

Following output files are generated automatically:

* `Makefile`
* `Dockerfile`
* `.dockerignore`
* `.gitignore`
* `.golangci.yml`
* `.markdownlint.json`
* `.golangci.yaml`
* `.codecov.yml`
* `LICENSE`

## Access Tokens

Kres can leverage API access tokens to set up build environment or settings for the project:

* `GITHUB_TOKEN` environment variable should contain GitHub API personal access token with `repo` scope
  (and `read:org` scope if `releaseTeam` is set, see below).

## Repository Protection

When `GITHUB_TOKEN` is set, Kres protects the repository with GitHub rulesets (named `kres: ...`), which apply to the admins as well:

* the main branch and `release-*` branches accept only approved pull requests with passing status checks;
* pull requests can be merged only with a fast-forward push, which keeps the original commit signatures: squash, rebase and merge commits are blocked in the GitHub UI;
* a `release-*` branch can be created only from a commit which passed the `default` check;
* `renovate/` branches can be created and updated only by the Renovate app;
* any other branch can't be created or updated, so pull requests should be submitted from a fork;
* release tags can't be moved or deleted.

The classic branch protection of the main and `release-*` branches is replaced by the rulesets.

The defaults can be changed in `.kres.yaml`:

```yaml
---
kind: common.Repository
spec:
  # allow any branch, e.g. for private repositories
  allowOriginBranches: false
  # additional branches which can be created and updated
  allowedBranches:
    - gh-pages
    - dependabot/**/*
  # only this team can create release branches and tags
  releaseTeam: release-managers
  releaseTags:
    - v*
    - pkg/*/v*
  # log the changes instead of applying them
  dryRun: false
```

## Running Kres

When running Kres for the first time, run it manually via Docker container:

```bash
docker run --rm -v ${PWD}:/src -w /src -e GITHUB_TOKEN ghcr.io/siderolabs/kres:latest
```

To update build instructions:

```bash
make rekres
```
