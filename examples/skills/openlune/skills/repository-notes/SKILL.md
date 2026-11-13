---
name: repository-notes
description: Summarize repository changes when preparing a handoff or review.
license: MIT
compatibility: Git is needed only when using the optional status script.
metadata:
  author: OpenLune contributors
---
# Repository notes

Summarize repository changes using the three-part outline: scope, behavior, checks.

Read [the checklist](references/checklist.md) before writing the summary. Keep
observed results separate from suggested checks. Preserve exact commands and paths
when they help the reader reproduce a result.

If a quick file inventory is useful, run this skill's `scripts/status.sh` from the
repository root. It only reports Git status. The skill does not install Git or
change the client's tool permissions.
