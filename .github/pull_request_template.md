## Summary

<!-- The problem or need in a sentence or two, then how this solves it, not a diff restatement. Name what is left out on purpose. Non-trivial? Add the smallest helpful visual: pseudocode, call tree, component tree, file tree, diff sketch, Mermaid. -->

## Evidence

<!-- What you did and what changed, in one or two sentences, exact enough to repeat. "Tests pass" alone is insufficient.
Then fill in the table. One row is one thing you compared, named in the first column; each cell is what a real run showed: a screenshot, output or a number, not a description of the code. Put the result in the column titles, e.g. "Before (total 0 €)".
- UI change: one row per screen and size, e.g. "Cart, 390px". Images go in the cells, never below the list. Motion or timing: add a short video.
- Bug fix or logic: one row per case, with the same input before and after.
- Speed or cost: the number, its unit and how many runs.
- New feature: "Before" is the page without it. No "Before" to show: write why in the cell.
- Past three rows, put the rest in a second table inside <details><summary>N more comparisons</summary>, with a blank line after the summary.
- Nothing to compare: delete the table.
Upload assets here, never commit them. Long output or numbers: `gh pr-artifact publish` as `Evidence`, or a collapsed <details> block. -->

| What | Before | After |
| --- | --- | --- |
| | | |

**Checked:** <!-- browser, size and theme; tests and their results -->

**Not checked:** <!-- anything unverified, or "nothing" -->

**Independent review:** <!-- one-way door, money, access or personal data; otherwise delete this line. Who reviewed it, at which commit, and each finding with its answer, or "not yet" -->

## Risk

**Door:** <!-- one-way | two-way, and why when one-way or not obvious -->

**Blast Radius:** <!-- isolated, single-module, cross-client, breaking, ... plus what could go wrong, and how we'd notice (Sentry, a log, a customer) -->

<!-- Only when someone must act on or look at staging or production (existing data, a setting, permission, command or outside service), add:

## Rollout

**Do:**
- [ ] before/after the merge or deploy, staging/production: setting, permission, SQL or command

**Check:**
- [ ] what to look at, and what the correct result is
-->

<!-- End with one short line: who or which model wrote it and in which harness, then every model or person who really reviewed it, and the app that ran the harness last:
<sub><model> in <harness>, reviewed by <model> and <model>, via <app>.</sub>
Example: <sub>Claude Opus 5.6 in Claude Code, reviewed by Gemini 4 Neon, via T3 Code.</sub>
Leave out a part that doesn't apply: no reviewer, or a harness run on its own. -->
