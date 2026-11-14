---
# Keep authored metadata, comments and quoting intact.
name: "Review Changes"
description: >-
  Review repository changes for correctness when asked for a code review.
license: MIT
compatibility: Requires Git.
metadata:
  author: OpenLune contributors
  revision: "1"
---
# Review changes

Read [guidance](references/guide.md) and use scripts/check.sh when needed.

Keep these as authored: $ARGUMENTS ${CLAUDE_SKILL_DIR} {{.Name}} $(touch marker).
!`printf 'native dynamic context'`
