# Git

How `internal/git` runs git. There is no libgit2: every feature is a git
command whose output is parsed once.

## Running git

`Run` is `git -C root …` with a 60 s timeout, English messages in any locale,
no optional locks (`GIT_OPTIONAL_LOCKS=0`), and no credential prompt: a push
that needs one fails instead of hanging.
Every failure is a `*git.Error`. Test its exit status, never the message:

```go
if git.ExitCode(err) == 1 { … }          // diff --quiet: the file differs
errors.Is(err, context.DeadlineExceeded) // the 60 s timeout fired
```

Commit, merge, push, pull and switch run the repository's hooks, so they go
through `runHooks`. Only git's trace says which hook failed and with what
status, so it records one for the call.

## Projects and worktrees

A project is a repository's main worktree, kept in `state.json`. Each of its
worktrees is a workspace, where sessions run.

Paths are kept the way git prints them: `realPath` resolves what a client sends,
or macOS's `/var` symlink and Windows' short names would not compare equal.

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

- `project.add` resolves a linked worktree to its project.
- `workspace.list` keeps the order `workspace.move` saved, git's for the rest.
- `workspace.new` creates a missing branch; without a name it takes
  `RandomBranch`.
- `workspace.remove` refuses the main worktree, then one git would keep
  (`CheckRemovable`, `foreignLock`), then one with sessions: a client kills
  those on `ErrHasSessions`, and only when nothing else is in the way.
- `Discover` finds nested repositories up to two levels down.

**Parent:** a linked worktree's `parent` is the one its branch was made from,
read from the reflogs (`Forks`). Where the reflog names only `HEAD` or a commit,
it is the branch that stood at that commit first; one that came there by a
fast-forward does not count. A branch made on the main branch, local or a
remote's, has none, nor one made from a worktree before its first commit.

**Locks:** Claude Code locks a worktree it enters, and `git worktree remove`
refuses a locked one. `unlockStale` unlocks it when that claude is gone (its pid
too, or reused). One still running refuses the removal, as any other lock does.

## Status

The TUI reads status off the UI goroutine: on its 2 s tick, and at once after
anything it changes (a save, a stage, a commit).

- **Backing off:** each refresh that finds nothing new doubles the wait before
  the next, up to 16 s (`gitWait`).
- **Waking** (`gitAwake`): input, output of a session in the workspace, or an
  index that moved (`IndexStamp`), as by a commit in a shell elsewhere.
- **Slow repositories:** the tick waits at least 10x what the last refresh took,
  so a status that takes 0.5 s is read every 5 s.
- **Nested repositories** are looked for at most every 30 s.
- **A start** begins the first refresh while the daemon lists the workspaces
  (`gitAhead`).
- **Open files and diffs** read again only when a refresh found a change or the
  file itself moved (`readStamp`).

```text
 refreshGit (skipped while the last one runs)
   Discover(workspace) ─▶ repository roots
   per root, a few at once (Each), Stat:
     git status --porcelain -z --branch --renames --untracked-files=all
                --ignored=matching
       └─ parseStatus ─▶ Branch, Upstream, Ahead, Behind, entries, Ignored
     git remote -v, only where .git/config names none ─▶ NoRemote
     gitDir, read from .git ─▶ operationIn ─▶ Op, MergeMsg
   Decorations: entries + Ignored ─▶ letters in Files
   gitMsg ─▶ Model.Update
```

The walk for untracked files is most of the cost on a large worktree, so one
`git status` gives the ignored paths too. 50 000 files with a 120 000-file
`node_modules` took git 0.78 of a core idle, now 0.09. pando's own part of a
refresh is under a millisecond, and a walk of its own to tell that nothing
changed costs as much as git's: a stat per file either way.

- **Entries** fall into `Staged` (X), `Changes` (Y; `??` as `U`, which the view
  splits off as Untracked) and `Conflicts` (letter `!`, the pair in `XY`).
- **Operation in progress** is read from the worktree's own git dir
  (`operationIn`).
- **Paths** go to git through `literal`: `[id].ts` is a name, not a pattern that
  takes `i.ts` with it.

### Patches and discarding

- `Diff` of a conflict is `diff --ours`, a two-way diff.
- `Uncommitted` is every entry's patch from one `git diff` a side, however many
  files changed. Untracked files are read in Go, up to 1 MiB each and 16 MiB
  together.
- `Continue` goes on with a rebase, or commits a merge or cherry-pick, with
  git's own message when the box is empty.
- `Discard` brings files or a folder back as the index has them, `maxPaths` to a
  git command, `DiscardTracked` every tracked file. Both refuse where a folder
  took a file's place, or a file its folder's, because git would delete it and
  what is in it may be nowhere else. A file the index has by name alone
  (`git add -N`) becomes untracked, its text left, also when all its lines are
  reverted.
- `DeleteUntracked`, also what `Discard` does to an untracked file, cannot be
  undone. It refuses such a folder too, a repository of its own (`Nested`) and a
  path outside the root.

## Staging selected lines

`ApplyLines` rebuilds the whole target file from a full-context diff, so no
hunk offsets go wrong:

```text
 diff --unified=1000000000 [--cached] ─▶ pickLines ─▶ content
 content ─ git hash-object -w --no-filters --stdin ─▶ sha
           git update-index --add --cacheinfo MODE,sha,PATH
```

- `MODE` is the one the index has, a staged deletion's the diff's, so an
  executable bit survives. A mode change is no line and stays where it is.
- All the lines of a file that is new or gone, a symlink or a submodule go
  through `git add` and `git reset`. Some lines of the last two are refused, and
  so is a revert of them.
- Reverting lines writes the working tree file instead.
- A diff that changed since it was drawn is refused, as its line numbers are of
  another text (`applyPick`), and so is one whose old side is not the staged
  text, as a `textconv` shows it.

## Revisions

`Revisions` lists a file's history newest first, following renames, its
uncommitted changes as the first row. `RevisionDiff` is one revision's patch.

The views fetch diffs with full context and fold them themselves. One too long,
or a merge's combined diff, is fetched again with git's three lines
([04_preview.md](04_preview.md#diffs-and-revisions)).

An editor's gutter compares the file with its staged text, and with its
committed text too when it has staged changes (`FileAt`). An untracked file, one
in conflict or a symlink has neither. The quick diff's Stage Change is
`StageChange`: the change's lines go in with the file's own endings and through
its filters (`hash-object --path`), the others as they were staged.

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

_Rename Branch…_ and _Create new branch…_ clean the typed name
(`SanitizeBranch`): "fix the login?" makes `fix-the-login-`. _Delete Branch…_
leaves out the checked-out one, _Merge Branch…_ HEAD's branch and its upstream.

## Commit and sync

- `Sync` is `pull --rebase --autostash`, then `push`. It says so when the
  uncommitted changes conflict on their way back.
- `Publish` pushes the branch shown when `S` was pressed, or `HEAD` right after
  a commit, and sets the upstream.
- Commit & Push syncs, or publishes while the branch has no upstream. Without
  any remote (`NoRemote`) there is nothing to press.
- `ReadLog` is the commit list. A branch's own commits are those not on the main
  branch (`mainBranch`), local or on any remote; what the branch changed is
  committed work only.
