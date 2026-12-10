# Tasks

Per AGENTS.md §5: one task, one commit, hooks passing, each commit stands on its own. This change is repo tooling (`skip_specs: true`); there is no Go code to test, so verification is lint-level plus the live checks after merge.

## 1. Repository state

- [x] 1.1 Create the `needs-info` (e.g. color `d4c5f9`, description "Waiting on the reporter for details a spec needs") and `spec-ready` (e.g. color `0e8a16`, description "Carries everything an OpenSpec proposal needs") labels with `gh api repos/PandaCubGames/Who-Am-I/labels`. Verify both appear in `gh api repos/PandaCubGames/Who-Am-I/labels --jq '.[].name'`. Commit as the ticked checkbox alone (no files change).

## 2. Workflow

- [x] 2.1 Add `.github/workflows/issue-triage.yml`. First resolve the latest release of `anthropics/claude-code-action` and the minimal `permissions` its documentation requires; pin the action to that release's full commit SHA with the version in a comment. The workflow: triggers `issues: [opened]`, `issue_comment: [created]`, `workflow_dispatch` (issue number input); job guards `github.event.issue.pull_request == null`, `github.event.sender.type != 'Bot'`, issue state open; `concurrency: issue-triage-<number>` with `cancel-in-progress: true`; workflow-level `permissions` of at most `issues: write`, `contents: read` plus the action's documented minimum; `ANTHROPIC_API_KEY` from Actions secrets; the fixed triage prompt from `design.md` Decision 4, with event data passed via `env:`, never interpolated into `run:`. Verify: the `check-yaml` hook passes, and the prompt names both labels and all five checklist points.
- [ ] 2.2 Review the finished workflow line by line against the AGENTS.md §8 workflow-security checklist (SHA pinning, minimal permissions, `env:` passing, pinned versions) and against the guards (PR comments excluded, bot comments excluded, closed issues excluded). Commit the ticked checkbox, with any fixes the review found, as the record of the check.

## 3. Documentation

- [ ] 3.1 Document the triage flow where the issue rules live: in `AGENTS.md` (AI agent setup — the issue bullets) add that new issues are triaged by the Claude action, `needs-info`/`spec-ready` meanings, and that `spec-ready` is the signal an issue can start `/opsx:propose`; mirror the summary in `CONTRIBUTING.md` and add the `ANTHROPIC_API_KEY` secret name (name only) to the setup notes; update `CHANGELOG.md`. Verify the three files stay consistent with each other and with the workflow's actual behavior; hooks pass.

## Workflow follow-up

- Open the GitHub issue for this change on the owner's approval (AGENTS.md); the implementing PR body says `Closes #<n>`.
- The owner adds the `ANTHROPIC_API_KEY` secret in Settings → Secrets and variables → Actions (value never enters the repository or chat).
- After merge: open a deliberately thin test issue and check the bot asks questions and sets `needs-info`; answer them and check it flips to `spec-ready`. Re-triage an existing issue with `workflow_dispatch` if wanted.
- Archive the change with `/opsx:archive` after the owner merges the PR.
