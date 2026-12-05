---
module: .github/
files: 2
source: 8d49b9cff9d06042
generated_by: DocNevis (claude-haiku-5-5)
---

# .github/

## Purpose

GitHub Actions workflow that runs the docnevis/docnevis action to check and fix documentation on pull requests and pushes to main. Its behavior depends on which event triggered it.

## Key files

- `.github/workflows/docs.yml`: Only file in this module. Defines the Docs workflow: triggers, permissions, concurrency group, checkout (actions/checkout@v7), and the docnevis action invocation with mode and fail-on chosen per event, targeting docs repo docnevis/sample-go-docs.
- `.github/dependabot.yml`: Weekly Dependabot config (github-actions ecosystem, directory /) that opens pull requests when an Action this repository uses, such as docnevis, has a new release.

## Public surface

- Workflow name: Docs (job id: docnevis, runs on ubuntu-latest)
- Triggers: pull_request (all) and push to branch main
- Required repo secrets: ANTHROPIC_API_KEY (env) and DOCS_TOKEN (passed as docs-token input)
- Action inputs passed: docs-repository (docnevis/sample-go-docs), docs-token, mode (pr on push, report otherwise), fail-on (never on push, any otherwise)
- Checkout: actions/checkout@v7 with fetch-depth 0
- Concurrency: group docs-${{ github.ref }}, cancel-in-progress true only for pull_request events

## How it works

The job checks out the repo with fetch-depth 0 so the action can diff a pull request against its base. It then runs docnevis/docnevis@v0.1.2 with ANTHROPIC_API_KEY from secrets. It also passes docs-repository docnevis/sample-go-docs and docs-token from the DOCS_TOKEN secret, so fixes are written to that separate docs repository. On pull_request events the action runs in report mode and fails the job if any docs need attention. On push to main it runs in pr mode with fail-on never, so it opens or updates a pull request containing doc fixes and does not fail the run. The job holds contents: write and pull-requests: write permissions. A concurrency group keyed on github.ref allows one run per branch: on pull_request, a new run cancels the one in progress, while on push a newer run waits and replaces an older waiting run.

## Watch out for

- Changing the mode or fail-on expressions changes both reporting and whether PRs get blocked; pull_request runs fail on any doc finding.
- docnevis/docnevis is pinned to @v0.1.2, so moving to a newer release requires editing this file. Dependabot (.github/dependabot.yml) opens weekly pull requests for new Action releases.
- actions/checkout must keep fetch-depth: 0 for pull-request comparison against the base branch to work.
- The job needs the ANTHROPIC_API_KEY and DOCS_TOKEN repository secrets; without them the action lacks credentials or cannot access the docs repository.
- docs-repository is hardcoded to docnevis/sample-go-docs; changing the target docs repo means editing this file and checking DOCS_TOKEN's access to it.
- Write permissions on contents and pull-requests are needed for the push path, which creates PRs with doc fixes.
- Changing the concurrency group or cancel-in-progress expression changes whether a pull_request run can cancel an earlier one on the same ref, or whether pushes queue behind each other.
