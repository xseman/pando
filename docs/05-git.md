# Git

How `internal/git` runs git: projects and worktrees, status, staging
selected lines, branches, commits. No libgit2: every feature is a git command
whose output is parsed once.

## Running git

`Run` is `git -C root …` with a 60 s timeout, `GIT_TERMINAL_PROMPT=0` (a
credential prompt fails instead of hanging), `GIT_OPTIONAL_LOCKS=0` and
`LANGUAGE=en` (its messages English in any locale, as VS Code's).
Every failure is a `*git.Error` carrying the arguments, what it printed
(`Error()` is stderr, `Output()` stdout too) and the exit status. Test the
status, never the message:

```go
if git.ExitCode(err) == 1 { … }          // diff --quiet: the file differs
errors.Is(err, context.DeadlineExceeded) // the 60 s timeout fired
```

A command that runs the repository's hooks (commit, merge, push, pull,
switch) goes through `runHooks`: git says neither which hook failed nor its
exit status, only its trace does, so `GIT_TRACE2_EVENT` writes one to a
temporary directory for the call and `failedHook` reads `Error.Hook` and
`HookCode` from it.

## Projects and worktrees

A project is a repository's main worktree, kept in `state.json`; each of its
worktrees is a workspace, where sessions run. Paths are kept the way git
prints them: `realPath` (`filepath.EvalSymlinks`) resolves what a client
sends, macOS's `/var` symlink and Windows' short names (`RUNNER~1`) alike, so
the two compare equal.

```text
 state.json  projects: [/src/repo, /src/notes]
                             │
 /src/repo                   project = main worktree (git.MainRoot)
 ├─ .git/                    common dir, shared by every worktree
 │  └─ worktrees/feat-x/     the linked worktree's own git dir
 └─ libs/sub/  (.git)        nested repo: found by Discover, own status
                             │ git worktree add
 <data dir>/worktrees/repo/feat-x      ⑂ linked worktree, branch feat-x
 /src/notes                  not a repository: one workspace, Main
```

- `project.add` resolves a linked worktree to its project (`--git-common-dir`).
- `workspace.list` is `git worktree list --porcelain` per project, in the
  order `workspace.move` saved, git's order for the rest.
- A linked worktree's `parent` is the one its branch was made from
  (`Forks`): the branch its reflog's creation names, else, for `HEAD` or a
  commit, the branch whose reflog stood at that commit first, itself made
  below it; one that came there by a fast-forward does not count. `git log -g` and `git log --not <main branch>` (its remotes' too)
  once per project with two linked branches or more; a branch made on the
  main branch has none, nor one made from a worktree before its first commit.
- `workspace.new` takes a branch, or `RandomBranch`
  (`worktree/<adjective>-<noun>-<4 hex>`), creating it if missing.
- `workspace.remove` refuses the main worktree and one with sessions.
- `Discover` finds nested repositories up to two levels down.

Claude Code locks a worktree it enters (`claude session NAME (pid N start T)`)
and `git worktree remove` refuses a locked one. `unlockStale` unlocks it when
that pid is gone or reused; a claude still running refuses the removal; any
other lock is left to git.

## Status

The TUI reads status on its 2 s tick, off the UI goroutine, and at once
after anything it changes (a save, a stage, a commit). A refresh that finds
the status and every index (`IndexStamp`) as the last one did doubles the
wait before the next, up to 16 s (`gitWait`); a key, a click, a paste,
output of a session in the workspace, or an index that moved (a stat per
repository each tick: a stage or commit in a shell elsewhere) brings it back
to every tick (`gitAwake`). `Discover` runs at most every 30 s, and a root's git dir is
asked once. An open file or diff reads again only when a refresh found a
change (`gitGen`) or its file's time or size moved (`readStamp`):

```text
 refreshGit (skipped while the last one runs; the tick's tickGit also
             waits 10x what the last one took)
   Discover(workspace) ─▶ repository roots
   per root, Stat:
     git status --porcelain -z --branch --renames --untracked-files=all
                --ignored=matching
       └─ parseStatus ─▶ Branch, Upstream, Ahead, Behind, entries, Ignored
     git rev-parse --git-dir ─▶ operationIn ─▶ Op, MergeMsg
   Decorations: entries + Ignored ─▶ letters in Files
   gitMsg ─▶ Model.Update
```

- A status walks the worktree for untracked files, which on a large one is
  most of its cost: one walk gives the ignored paths too
  (`--ignored=matching`: what a pattern names, so `node_modules/` once but
  each file of `logs/` under `*.log`, the folder itself not dimmed, as in
  VS Code), and a status that takes 0.5 s is read
  every 5 s, not every 2. 50 000 files with a 120 000-file `node_modules`
  took git 0.78 of a core idle, now 0.09.

- Entries fall into `Staged` (X), `Changes` (Y; `??` as `U`, which the view
  splits off as Untracked) and `Conflicts` (`UU AA DD AU UA DU UD`, letter `!`,
  pair kept in `XY`).
- `operationIn` checks the worktree's own git dir as VS Code does:
  `MERGE_HEAD`, `rebase-merge`/`rebase-apply`, `CHERRY_PICK_HEAD`.
- `Diff` of a conflict is `diff --ours`, a two-way diff; an untracked file
  diffs against `/dev/null`.
- `Uncommitted` is every entry's patch: `diff --ours` and `diff --cached` once
  each over the whole repository, cut by file (`splitPatches`); untracked files
  are read in Go (`newFile`), up to 1 MiB each and 16 MiB together.
  `EntryPatch` reads one of them again.
- `Continue` runs `rebase --continue`, or commits a merge or cherry-pick,
  with git's `MERGE_MSG` (`--cleanup=strip`) when the box is empty.
- `Discard`: `checkout -- PATH`, a file or a folder, an untracked one
  removed; `DiscardTracked`: `checkout -- .`; both refuse where a folder took
  a file's place, as git would delete it whole; `DeleteUntracked` removes
  paths, refusing one outside the root, a repository of its own (`Nested`)
  and a folder that took a file's place under the question.
- A path goes to git as `:(literal)PATH` (`literal`): `[id].ts` is a name, not
  a pattern that takes `i.ts` with it.
- `Sync` pulls with `--rebase --autostash` and pushes, and says so when the
  uncommitted changes conflict on their way back.

## Staging selected lines

`ApplyLines` rebuilds the whole target file from a full-context diff, as
VS Code does, so no hunk offsets go wrong:

```text
 diff --unified=1000000000 [--cached] ─▶ pickLines ─▶ content
 content ─ git hash-object -w --no-filters --stdin ─▶ sha
           git update-index --add --cacheinfo MODE,sha,PATH
```

`MODE` comes from `git ls-files -s`, or from the diff for a staged deletion,
so an executable bit survives; a mode change is no line and stays where it is.
All the lines of a file that is new or gone, a symlink or a submodule are
staged with `git add` and unstaged with `git reset`; some lines of the last two
are refused, and so is a revert of them. Reverting lines writes the working
tree file instead. The
diff is read again first: one that changed since it was drawn is refused, as
its line numbers are of another text, and so is one whose old side is not the
staged text, as a `textconv` shows it.

## Revisions

`Revisions` lists a file's history newest first, following renames: its
uncommitted changes as a first row, then every commit. It returns revisions
or an error, never both; with no commits yet it is the one "Uncommitted
changes" row. `RevisionDiff` is one revision's patch.

The views fetch a file's diff, a revision's and a commit's (`git show
--unified=1000000000`) with full context and fold it themselves; one too
long or a merge's combined diff is fetched again with git's three lines
([04-preview.md](04-preview.md#diffs-and-revisions)).

An editor's gutter compares the file with its staged text, `git cat-file
--filters :./NAME` from its folder (`FileAt`), and a file with staged
changes with its committed text too (`HEAD:./NAME`), both read with each
load: an untracked file, one in conflict or a symlink has none. Its quick
diff's Stage Change rewrites the staged text with one change (`StageChange`,
`hash-object --path` and `update-index --cacheinfo`): the change's lines with
the file's own endings and through its filters, the others as they were staged.


## Branches

```text
git for-each-ref --sort=-creatordate refs/heads refs/remotes refs/tags
checkout: branch → git switch NAME
          remote → git switch --track NAME   (a local branch of that name wins)
          tag    → git switch --detach NAME
rename:   git branch -m NAME                 (the branch HEAD is on)
delete:   git branch -d NAME, "not fully merged" → a dialog, then -D
merge:    git merge REF, CONFLICT lines on stdout → "there are merge conflicts"
abort:    git merge --abort                  (Abort Merge, while a merge is in progress)
```

A branch checked out in another worktree opens that worktree instead.
The palette has VS Code's branch commands: _Checkout to…_ (`B`) is the
picker, _Checkout to (Detached)…_, _Create Branch…_ and _Create Branch
From…_ go straight to its rows; _Rename Branch…_ takes a name as a new
branch does, _Delete Branch…_ picks a local branch but the checked-out one,
_Merge Branch…_ (VS Code's _Merge…_) any ref but HEAD's branch and its
upstream.

_Create new branch…_ runs `git switch -c` on `SanitizeBranch`'s name, as VS
Code's `sanitizeBranchName`: whitespace and what git refuses become `-`,
leading dashes go, so "fix the login?" makes `fix-the-login-`.

## Commit and sync

- `Commit`, `Amend` (`--no-edit` with no message).
- `Messages`: the last 100 messages of `log`, the message box's `↑` history.
- `ReadLog`: the commit list. A branch's own commits are `log HEAD --not` the
  main branch, local and on every remote; the range from `merge-base HEAD
  <those refs>`, the one nearest to HEAD, is what the branch changed
  (`diff --numstat`, `Show`), committed work only. `mainBranch` is the branch
  a remote's `HEAD` names, else the one the project's own checkout is on.
- `Sync`: `pull --rebase --autostash`, then `push`.
- `Publish`: `push -u REMOTE refs/heads/BRANCH`, the branch shown when `S` was
  pressed; right after a commit, `HEAD`. Commit & Push syncs, and publishes
  instead while the branch has no upstream. `Stat` asks for the remotes only
  then (`NoRemote`): without any there is nothing to press.
