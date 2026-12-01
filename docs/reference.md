# Reference

This manual specifies the commands, environment variables, git refs, wire formats, JSON outputs, and
CUE schemas of the-valley.

Claims below separate code guarantees (`implemented`), instance configuration (`deployment choice`,
covering `valley.cue`, `services.valley`, `policy/`, and `identity/`), and mechanisms that do not
work yet (`not built`). Unless a rule or option is marked `deployment choice` or `not built`, it is
`implemented` at HEAD. See [Concepts and glossary](./concepts.md) for how the pieces fit together
and [A guide to working in the valley](./guide.md) for step-by-step workflows.

- [CLI reference](#cli-reference) — `valley` subcommands, flags, exit codes, naming rules, and host
  helpers.
- [Environment variables and configuration](#environment-variables-and-configuration) — git config
  keys, environment variables, client state files, and NixOS options.
- [Project storage ref layout and bounds](#project-storage-ref-layout-and-bounds) — ref namespaces,
  push permissions, object types, and size limits.
- [Wire formats and JSON schemas](#wire-formats-and-json-schemas) — change records, restack reports,
  review records, signed notes, digest manifests, transfer statements, outcome records, knots, CLI
  JSON contracts, the web export, and the web server.
- [CUE configuration schemas](#cue-configuration-schemas) — `schema/valley.cue`,
  `schema/verification.cue`, `schema/read.cue`, `schema/attestation.cue`, `schema/identity.cue`,
  `schema/node.cue`, and `schema/events.cue`.

---

## CLI reference

`valley` is the command-line tool for authoring, reviewing, approving, rebasing, and inspecting
changes and the plan graph.

```sh
valley <verb> [args]
```

### Naming changes, handles, branches, and requests

Commands that inspect or act on an existing change (`status`, `review`, `approve`, `rebase`,
`unready`, and `withdraw`) accept a Change ID, a short handle, or a branch name, whereas
`valley ready [<branch>]` takes a branch name as its positional argument.

```sh
valley status kqxm                        # by handle
valley status kqxmnxvpwlkmqtsrzyoukklnpmqrstuv  # by 32-letter Change ID
valley status demo:kqxm                   # by <repo>:<handle>
valley status topic                       # by branch name
valley status origin/topic                # explicitly as a branch
```

- **Change ID (`[k-z]{32}`):** A 32-character lowercase identifier using letters `k` through `z`.
  `valley ready` generates a new Change ID from 16 random bytes (encoding each nibble `0`–`15` as
  `z` down to `k`).
- **Handle (`[k-z]{4,32}`):** The shortest prefix of a Change ID (at least 4 characters) that no
  other change currently recorded on `origin` shares. A handle can lengthen if a later change shares
  its prefix. In single-repository commands, `<repo>:<handle>` is also accepted when `<repo>`
  matches the current repository's name. In multi-repository listings (`--all`), a Change ID
  recorded in more than one listed repository is formatted as `<repo>:<prefix>` in each.
- **Branch name:** Any ref name accepted by `git check-ref-format refs/heads/<name>`. No
  slash-separated segment may be empty, start with `.`, or end with `.lock`; the name may not end
  with `.`, contain `..` or `@{`, or contain ASCII control characters, space, or `~ ^ : ? * [ \`. In
  change records (`record.json`), `branch` must also be valid UTF-8; in restack reports
  (`report.json`), branch names are additionally bounded to 255 bytes (`maxBranchLen = 255`).
- **Resolution order:**
  - A name starting with `origin/` is always treated as the branch `<branch>`.
  - A handle that is also a branch name on `origin` is refused as ambiguous unless the change's
    active version records that branch.
  - When a branch name is given (with or without `origin/`), `review`, `approve`, `rebase`,
    `unready`, `withdraw`, and `status` check all records on `origin` whose active version has not
    landed (`landed` or `landed-recorded`). If exactly one unlanded change's active version records
    that branch, the command acts on that change at its recorded active version head. If more than
    one unlanded change's active version records that branch, the command refuses and lists the
    colliding changes. If no unlanded change is on that branch, `status`, `review`, `approve`, and
    `rebase` act on the branch directly, whereas `unready` and `withdraw` refuse because they
    require a recorded change.
- **Request name (`<request>`):**
  - For a recorded change: `c-<change-id>` (such as `c-nxvpwlkmqtsrzyoukklnpmqrstuvwxyz`), stored at
    `refs/the-valley/integration-requests/main/c-<change-id>`.
  - For an unrecorded branch: the branch name with every `/` replaced by `-`. A branch whose request
    name would take the reserved `c-<change-id>` shape is refused by `valley approve` and
    `valley status`.
- **Principal, project, and run names:** Must match `^[a-zA-Z0-9][a-zA-Z0-9._-]*$`. In the plan
  graph, principal, project, and run names are additionally bounded to 64 bytes (`MaxName = 64`).

### Exit codes and git environment sanitization

Every `valley` command sanitizes git object-replacement environment variables before running git and
exits with a small set of status codes. `valley flow` runs no git and exits with the status of the
program it runs ([`valley flow`](#valley-flow)).

```sh
export GIT_NO_REPLACE_OBJECTS=1
unset GIT_REPLACE_REF_BASE GIT_GRAFT_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
```

| Exit code | Meaning                                                                                                                                                                                                                                                           |
| :-------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `0`       | Command succeeded (`self-update` also exits `0` when already up to date, when another run holds the lock, when pinned, or when the current branch tip already failed and `--retry` is not given).                                                                 |
| `1`       | Command refused or failed (invalid state, failed check, rejected push, missing git config, runtime error, invalid CLI flags in `status`, `ready`, `unready`, `withdraw`, `changes`, `pending`, `rebase`, `plan`, `tail`, `replay` or `help`, or an unknown verb). |
| `2`       | Invalid `valley knot` or `valley self-update` CLI usage, or bad `VALLEY_NOW` timestamp in `knot` or `plan`.                                                                                                                                                       |
| `3`       | Plan graph compare-and-set or precondition conflict in `valley knot` (such as concurrent modification of a field without `--force`, a failed `--if <field>=<value>` check, or a claim held by another run).                                                       |
| `126`     | `valley flow` found `valley-flow` on `PATH`, but executing it failed.                                                                                                                                                                                             |
| `127`     | `valley flow` found no executable `valley-flow` on `PATH` (relative entries do not count).                                                                                                                                                                        |
| `130`     | Interrupted by `SIGINT` or `SIGTERM` during `valley review`, `valley approve`, `valley rebase`, `valley checks --build`, or `valley self-update`.                                                                                                                 |

### `valley ready`

`valley ready` creates or updates a change record on `origin`
(`refs/the-valley/changes/main/<change-id>`) and marks its active version `ready`.

```sh
valley ready --stamp
valley ready [--head <sha>] [--change <id>] [--if-active <sha>] [--stamp] [<branch>]
```

- **Arguments and flags:**
  - `[<branch>]`: Branch name (with or without `origin/`). Defaults to the current checked-out
    branch (`git symbolic-ref --short HEAD`).
  - `--stamp`: For a new change whose local branch tip is not yet on `origin`, amends the local
    branch head with a `Change-Id: <id>` trailer, pushes the branch to `origin` with a lease on the
    remote branch state read at start, and creates `v1`. Refused if the change already has a record
    on `origin`, if the local head commit is already on `origin/<branch>`, or if combined with
    `--head` or `--if-active`.
  - `--head <sha>`: Marks a specific commit `<sha>` ready instead of `origin/<branch>`. `<sha>` must
    already be an ancestor of `origin/<branch>`.
  - `--change <id>`: Selects a change by its 32-letter ID. Use it to choose among several live
    changes on a branch, or to update a change from another branch or revive a withdrawn change when
    the head carries no ID.
  - `--if-active <sha>`: Full commit object ID. Adds the new version only if the change is currently
    `ready` and its active version's head is `<sha>`.
- **Behavior:**
  - Requires `git config valley.principal` to be set to a valid principal name.
  - Takes the ID from `--change`, the head's `change-id` header (`jj`), or its `Change-Id:` trailer,
    in that order. Even with `--change`, the command refuses malformed or repeated headers or
    trailers, or a header and trailer that disagree.
  - With no ID from the flag or head, looks on `origin` for unlanded `ready` or `draft` changes
    whose active version names the branch. It uses a sole match. With several matches, it lists them
    and asks for `--change`. With no match, it generates a new ID, so a branch name can be reused
    after its change lands or is withdrawn.
  - Refuses if the commit is already an ancestor of `origin/main`, has no merge base or multiple
    merge bases with `origin/main`, or includes a merge commit in `base..head`.
  - If the change has no record on `origin`, creates `v1` (`state: "ready"`, `seq: 1`, `active: 1`).
    If the change is `draft` or `withdrawn` and the target head equals the active version's head,
    transitions the record back to `ready` (`seq + 1`) without adding a version. If the change is
    already `ready` at the active version's head, refuses because the head has not changed.
    Otherwise, appends `v(N+1)` (`state: "ready"`, `seq + 1`, `active: N+1`).
  - Pushes `refs/the-valley/changes/main/<id>` with `--force-with-lease` on the prior record commit
    and prints `<repo> <handle> v<n> ready`. A second line names the handle for a branch match or
    shows the ID generated without `--stamp`.
  - If the change and the fetched `origin/main` differ from their merge base on any of the same
    paths, warns on `stderr` that a restack is likely to conflict. The warning gives a rebase
    command, shows up to three paths and counts the rest. The command still exits `0`. If Git cannot
    compute the overlap, the command skips the warning.

### `valley unready`

`valley unready` pauses a `ready` change by setting its recorded state to `draft`.

```sh
valley unready kqxm
valley unready <change>
```

- **Behavior:** Requires `git config valley.principal`. Reads the change record on `origin` (by
  Change ID, handle, or a branch that an unlanded change's active version is on); refuses and exits
  `1` if the change is already `draft` or `withdrawn`. Otherwise writes a single-parent record
  commit (`P = [old]`) setting `state: "draft"` and incrementing `seq` by 1, leased on `old`. Prints
  a note to `stderr` if a pending integration request still exists on `origin` (an existing request
  is not deleted by `unready`, and the integrator refuses to land it while the change is `draft`, so
  it stands until the change is readied again).

### `valley withdraw`

`valley withdraw` marks a `ready` or `draft` change `withdrawn` so the integrator voids its pending
requests on its next pass.

```sh
valley withdraw kqxm
valley withdraw <change>
```

- **Behavior:** Requires `git config valley.principal`. Reads the change record on `origin` (by
  Change ID, handle, or a branch that an unlanded change's active version is on); refuses and exits
  `1` if the change is already `withdrawn`. Otherwise writes a single-parent record commit
  (`P = [old]`) setting `state: "withdrawn"` and incrementing `seq` by 1, leased on `old`. If a
  pending request exists on `origin`, warns on `stderr` that the integrator will delete it on its
  next pass while the change stays `withdrawn` (if the change is readied again before that pass, a
  holder of the `approve` grant, also accepted as `request`, must delete the request ref directly).

### `valley pending`

`valley pending` lists what waits on you and what is moving, across one project or, with `--all`,
every project the host serves. It opens with one line on `main`'s state for each project whose
policy declares follow checks; a project without them has no line:

```text
main  ✓ clear · checks passed at c1620ef
main  ◐ clearing · worker-e2e running · covers kqxm, 8be04d7
main  ✗ muddy · worker-e2e failed at a4ba77e · covers wtzn
  see: valley telemetry read --source worker
```

`clearing` names each due check as `due` or `running`, and `covers` the landings since its last pass
that set it due: each by its change's handle, or by its short commit ID when the `main` commit
carries no `Change-Id`. `muddy` names each check whose newest run on `main` failed to build or to
evaluate since its last pass (see
[Follow runs and main's state](architecture.md#follow-runs-and-mains-state)).

With the host's telemetry `observe` grant, `valley pending` prints one `host` entry alongside `main`
for each `failed`, `stale`, or `unavailable` source. The `see:` line gives the log command.

```text
host  mirrors  failed · valley-publish@app.service: activating, result exit-code, status 1
      see: valley telemetry read --source mirrors --logs
```

Each entry shows the collector's one-line detail. When several units fail, the entry lists up to
five failing units on separate lines and counts any others as `and N more`. With `--all`, each entry
still appears once for the host.

Sources in `idle`, `active`, or `disabled` state produce no entry. A missing collector or a key
without the `observe` grant also produces no entry or warning.

Two sections follow, then one line of counts:

```text
needs you (2, in landing order)
  1  kqxm v3  checks 18/18 · stack of 2                                    19m
     add greeting · oc-6335749
     conflicts with mytm
  2  wnzs v2  6 checks pending                                             42m
     the guest's tools follow main

moving (3)
  ◐ mytm v5  approved · 6 checks pending
    conflicts with kqxm
  ✗ rwzt v2  worker-e2e failed
  ✗ xzus v3  restack: a conflict rebasing xzus onto main at a1b2c3d, in go.mod

2 drafts · 5 branches no change is on · valley pending --drafts --branches
```

- **needs you:** The `ready` changes whose active version has not landed, that wait on an approval.
  Each row gives the handle and active version, the checks as passed out of required, or how many
  are pending when not all passed, and how long the version has been ready; the title, and the first
  linked knot's ID, go under it. A change whose head another waiting change's head contains folds
  into that change's row, as `stack of N`: approving the top lands every layer. When nothing waits,
  one line says `nothing needs you`.
- **Landing order:** Rows are numbered oldest ready first, then by project and Change ID. That is
  the order the check worker builds versions in, and the integrator lands an approved request once
  its evidence is complete. A version became ready when its change's record was last written; a
  record holds no time, so the record commit's time is read. The worker orders by the scan in which
  it first saw each version, so versions readied between the same two scans may land in either
  order.
- **moving:** The `ready` changes that need no approval now, one line each, in the same order: `◐`
  approved, with its checks, waiting on them and the integrator; `✗` a required check failed, named;
  `✗` a current restack report says a conflict, or `◇` that the restack held, with what the report
  says. A change is approved when its active version has an integration request at its head, or when
  the request names an earlier version's head whose approval carries to the active version, under
  the rules review applies when a change moves while it is shown (`status/carry.go`). A request
  whose approval does not carry leaves the change under `needs you`.
- **Conflicts:** Under a row, `conflicts with mytm` names the project's other `ready` changes that
  conflict with it: landing either makes the other need a rebase. Two changes are compared by the
  merge the integrator makes of one once the other lands: both heads merged on `main`'s tip, from
  that tip. Layers of one stack are never compared. A pair with a head not on `main`'s tip awaits a
  restack and is not compared. At most 64 merges run in one listing, and the pairs past them are not
  compared either. One line under the sections counts the pairs not compared and why, as
  `2 pairs not compared: awaiting restack`. With `--checks` or `-v`, a row names the conflicted
  paths of each change it conflicts with, as `conflicts with mytm: go.mod, docs/guide.md`.
- **Counts:** The drafts and the unrecorded branches ahead of `main` that no landed version's head
  reaches, with the flags that list them. Older versions of a change are never listed.
- **Blocks:** `--drafts`, `--branches` and `-v` print blocks. A block's first line is the name, with
  its head's age and author; under it come the title, then the commits and diff it adds to the
  nearest listed entry its head contains, or to `main`. A stack is its top, then every entry the top
  contains, at one indentation, each before the entries it contains; an entry not on the one listed
  after it says `on <base>`. A block also says `includes <handle>` for an unlanded change its head
  contains that is not listed, such as a `withdrawn` one, `uncertain` when the version may have
  landed without its evidence being stored, and what a current restack report says.
- **Signers:** `valley pending` and `valley changes` display evidence and authorise nothing. Each
  reads the host's signers publication once per repository directory in a command, and checks
  transfer statements, evidence and, in `pending`, main's walk against it. With `--all`, a command
  reads once for each project, and may read one host's publication once for transfer verification
  and again for a project's evidence. A key revoked while a listing runs is honoured by the next.
  `approve`, the approve step of `review` and `valley checks --build` assess evidence, to authorise
  or to report a build result, and read the publication afresh at each assessment.
- **Cost:** For each project with a ready change, or with a draft that `--drafts --checks` lists,
  reading the checks reads the policy once, takes the evidence refs from the listing's read of
  `origin`, fetches the evidence once for all heads, and runs one `attest verify` per head over all
  its notes, the heads side by side, at most one per CPU. It costs nothing for a project without
  one. For a project with two or more ready changes, comparing them runs one `git merge-tree` for
  each pair whose answer is not remembered. An answer depends only on `main`'s tip and the two
  heads, so it is kept in the client cache, under `$XDG_CACHE_HOME/valley/transfers/pairs`, and a
  listing that has compared a pair before runs no merge for it. `valley pending` also writes the
  shell-completion handle cache for the current repository at `<git-common-dir>/valley/handles`.

```sh
valley pending
valley pending [--all] [--repo <name>] [--checks] [--drafts] [--branches] [--json] [-v] [--known-signers <file>] [--integrator-name <name>]
```

- **Flags:**
  - `--all`: Queries every project listed at `refs/the-valley/projects` in the instance repository
    (discovered via `policy/valley` on `origin/main` or `policy/instance/` when the current repo is
    the instance repo), keeping clones under `$XDG_CACHE_HOME/valley/repos`, as one listing: each
    `main` line and row names its project, and the rows of every project share one landing order. A
    project that cannot be read says so on the first lines. If discovery is unavailable and `--repo`
    is not set, warns on `stderr` and lists the current repository alone.
  - `--repo <name>`: Queries that one project, each line naming it. When `<name>` matches the
    current repository, reads the local repository directly without discovery; when passed together
    with `--all`, `--repo` takes precedence.
  - `--checks`: Adds two lines to each row: how many checks the composed verification policy
    requires of the change, grouped by `quick` and `slow` cost, and the state of those checks, as
    `valley changes --checks` reads it, naming each check that failed:
    `checks: 18 passed, 1 failed (valley-request)` or `checks: 12 passed, 7 pending`. When the
    host's worker telemetry holds the version's builds, the line goes on with their
    [build times](#build-times): the total, the evaluation, and each check that grew against its
    baseline, as in
    `checks: 21 passed in 9m10s (eval 24s); worker-e2e 431s, +100s against its recent 331s`. When no
    note records a failure and the worker's newest build of a pending check failed
    ([worker reports](#worker-reports)), the line names it after the pending count, as
    `checks: 18 passed, 1 pending (valley-request failed in the worker's build, 5m ago)`, and a line
    under it names the command that reads the worker's report:
    `see: valley telemetry read --source worker --logs`. The row says the same in place of its
    count, as `✗ valley-request failed in the worker's build, 5m ago`, with or without `--checks`.
    With `--drafts`, each draft's block carries the same lines, and its name line says its checks in
    a row's words: `checks 18/18`, `2 checks pending`,
    `✗ valley-request failed in the worker's build, 5m ago`, or `✗ valley-request failed`. A draft's
    checks are read only when `--drafts` lists it. With `--json`, the active version of each ready
    change carries the same [`checks`](#version-checks) object, and with `--drafts` so does that of
    each draft that has not landed.
  - `--drafts`, `--branches`: List the drafts, or the branches no change is on, as blocks in place
    of their count. Each listing stacks its own entries.
  - `--json`: Emits [`valley-pending/v1`](#valley-changesv1-and-valley-pendingv1) JSON. Includes
    `host_sources` at the top level; each change in `changes` has `approved`, `conflicts` and
    `conflicts_unknown` fields.
  - `-v`: Follows each row with its block, with its stack drawn in full and its full check state,
    and warns on `stderr` when a project's plan graph (`refs/the-valley/knots`) cannot be read.
  - `--known-signers <file>`, `--integrator-name <name>`: The known-signers file and the
    integrator's signing name a transfer statement is verified with. Each takes precedence over its
    environment variable and over the host's publication (see
    [Environment variables](#environment-variables)). When either value comes from the publication,
    its `signer-projects` file is read too. While that file names the integrator name, no transfer
    statement is verified. A publication whose `signer-projects` does not read is not used.

### `valley changes`

`valley changes` outputs every change recorded on `origin` across all recorded states (`ready`,
`draft`, and `withdrawn`, whether submitted or unlanded) as a
[`valley-changes/v1`](#valley-changesv1-and-valley-pendingv1) JSON document. Each `ready` change
that has not landed carries its `conflicts` with the project's other such changes, compared as
[`valley pending`](#valley-pending) compares them.

```sh
valley changes --json
valley changes --json [--all] [--repo <name>] [--checks] [-v] [--known-signers <file>] [--integrator-name <name>]
```

- **Flags:** `--json` (required; running `valley changes` without `--json` exits `1` and suggests
  `valley pending` for human output), `--all`, `--repo <name>`, `-v`, `--known-signers <file>` and
  `--integrator-name <name>` (as for [`valley pending`](#valley-pending)).
  - `--checks`: Adds a [`checks`](#version-checks) object to the active version of each ready change
    and each draft that has not landed as any version. It says which of the checks the policy
    requires passed, failed or are pending, what each nix check cost to build
    ([build times](#build-times)), and whether the worker's newest build of a check that has not
    passed failed ([worker reports](#worker-reports)). It costs what
    [`valley pending`](#valley-pending) costs to read the checks.

### `valley status`

`valley status` inspects a single change or branch on `origin`, reporting its active version,
landing state, restack report, pending integration request, and last recorded integrator outcome.

```sh
valley status kqxm
valley status [--json] [-v] [--known-signers <file>] [--integrator-name <name>] <change>
```

- **Arguments and flags:**
  - `<change>`: Change ID, handle, or branch name.
  - `--json`: Emits a single-line [`valley-status/v1`](#valley-statusv1) JSON object including
    linked knots.
  - `-v`: With `--json`, warns on `stderr` if the plan graph cannot be read.
  - `--known-signers <file>`, `--integrator-name <name>`: As for
    [`valley pending`](#valley-pending).
- **Behavior:** Fetches the needed objects from `origin` without updating `FETCH_HEAD` or moving any
  local branch. Computes one of 14 status states (`integrated`, `integrated-recorded`,
  `outdated-request`, `outcome-unreadable`, `voided-withdrawn`, `not-requested`,
  `awaiting-decision`, `awaiting-new-decision`, `stale`, `rejected`, `refused-not-ready`,
  `refused-merge`, `refused-approval`, or `failed`).

### `valley review`

`valley review` pages a change's diff (or a stack layer by layer from bottom to top), shows linked
knots and comparison against any prior approved version, and prompts to approve, rebase, view the
full diff, reject the remote branch, or skip. Just before the prompt, a ready change or a draft
shows the state of its checks and their [build times](#build-times) on one line, as
`valley pending --checks` shows it, including a pending check that failed in the worker's build.
`valley review` reads them in the background while it shows the diff and never waits for them: a
line not ready at the prompt is left out. `VALLEY_REVIEW_CHECKS_WAIT` sets how many seconds to wait
for it. With no change, it reviews each change that needs the operator in turn (see
[the walk](#the-walk)).

```sh
valley review kqxm
valley review [-v] [--build-here] [--approval-key <file> | --approval-piv] <change>
valley review [-v] [--build-here] [--approval-key <file> | --approval-piv] [--repo <name>]
```

- **Arguments and flags:**
  - `<change>`: Change ID, handle, or branch name. The change's active version must record a
    non-empty `branch`.
  - `--repo <name>`: With no change, walks that project alone.
  - `-v`: Warns on `stderr` if the plan graph, or the checks and their build times, cannot be read.
  - `--build-here`: Lets `[a]pprove` build, on this machine, the required `nix` checks that `origin`
    holds no evidence for, as `valley approve --build-here` does.
  - `--approval-key <file>`, `--approval-piv`: The approval key `[a]pprove` signs each approval
    with, as [`valley approve`](#valley-approve) selects one. A PIV session is opened and closed for
    each approval.
- **Comparison against the approved version (`status/compare.go`):**
  - Before paging a recorded change, `valley review` identifies the change's **approved version**:
    the greatest version `vM` below the shown version `vN` whose exact `head` commit is named on
    `origin` by a pending integration request or a `land`, `stale`, or `reject` outcome record under
    `c-<change-id>` or an unambiguous branch request name. If the greatest version with evidence is
    ambiguous, no fallback to an older version occurs.
  - If an approved version is found and both versions have a single merge base (`B0` and `B1`) on
    `origin/main`'s first-parent history with `B0` equal to or an ancestor of `B1`, review computes
    [`valley-delta-v1`](#canonical-digest-manifests-valley-tree-v1-valley-inputs-v1-valley-delta-v1)
    between each version's merge base and its head:
    - `clean`: Both versions produce the identical `valley-delta-v1` file delta. `valley review`
      prints
      `<change> v<n> at <head>: rebased since you approved v<m> at <old head>, with the same file changes.`,
      any commits `main` landed between the bases, and any changed commit message or author, and
      pages nothing.
    - `changed`: The deltas differ. `valley review` pages `rebased since you approved v<m>` when
      each commit has the same patch, message and author, or `edited since you approved v<m>`
      otherwise. A rebased version pages the paths whose delta entries differ, each with the
      landings between the bases that edited it, and the shown version's diff restricted to those
      paths. An edited version is set against the approved version carried onto the shown version's
      base (`git merge-tree --write-tree -z --merge-base=B₀ B₁ H₀`): it pages those paths grouped as
      carried unchanged, changed since `v<m>`, and in conflict with `main` (with the landings that
      edited each); `git diff <carried tree> H₁` outside the conflicts, under
      `── what v<n> changes beyond v<m> carried onto main <B₁> ──`; and, per conflicted path, the
      shown version's diff from the carry's conflict markers for a lone content conflict, or else
      `git diff B₀ H₀` and `git diff B₁ H₁` of the path. When the carry cannot be computed, it pages
      the paths, `git range-diff` and the shown version's diff instead. A changed commit message
      prints as a line diff. `valley review -v` adds each path's mode and SHA-256 in each version
      and, for an edited version, the landings of every path and `git range-diff`.
    - On a terminal, unless `NO_COLOR` is set, `valley style` styles the view after the diff pager,
      line for line; the buffer the editor opens stays plain.
    - `none`: No approved version can be compared; `valley review` pages the log, each commit with
      its whole message, and the diff against `origin/main` (or the layer below in a stack).
- **Interactive prompt actions:**
  - `[a]pprove` (or `[a]pprove all <n>` at the top of a stack, or `[a]pprove <lands>` on a lower
    layer): Approves the shown head as [`valley approve`](#valley-approve) does. It reuses the
    evidence `origin` holds for the required checks. When a required `nix` check has no evidence it
    can reuse, it files the request all the same, builds nothing, and names the check; with
    `--build-here` it builds that check instead. It runs the `command` checks, and any `nix` check
    it builds, in a temporary worktree of the shown head, signs attestations with
    `VALLEY_ATTEST_KEY`, and pushes the attestations and
    `refs/the-valley/integration-requests/main/<request>` in one atomic, leased `git push`. Not
    offered when the change (or any layer at or below it) is `draft` or `withdrawn`, or after its
    checks fail at that head.
  - `[b]ase onto main`: Offered only before paging a stack whose bottom does not fast-forward from
    `origin/main`, under the header `<top> · stack of <n> · behind main`. Rebases the stack onto
    `origin/main` as `valley rebase` does, then re-reads and re-pages the rebased commits. A change
    alone is never offered a rebase.
  - `[v]iew diff`: Pages the full log and diff against `origin/main` (or the layer below) regardless
    of approved-version comparison. A layer below the top offers it as `[v]iew full diff`.
  - `[r]eject`: Confirms and deletes the remote branch `refs/heads/<branch>` on `origin`, leased on
    the recorded head (offered only on a single change or the ready top of a stack). A change with a
    record is then withdrawn as [`valley withdraw`](#valley-withdraw) withdraws it, while its active
    version is still at the deleted head; `origin` accepts the withdrawal only from the change's
    owner or a holder of the `approve` grant. Review prints
    `rejected <branch>: deleted from origin · <handle> withdrawn`. When the withdrawal fails, the
    branch stays deleted, the line ends `· withdrawing <handle> failed` instead, and a second line
    reads `  run: valley withdraw <handle>`. A plain branch prints
    `rejected <branch>: deleted from origin`.
  - `[n]ext layer`: In a stack review, advances to the next layer up.
  - **Approved layers:** A stack review lists a layer below the top that is approved, as
    [`valley pending`](#valley-pending) defines it, as `(approved, not paged)` and does not page it.
    The top is always paged, even when approved.
  - `[s]kip` / `[s]top`: Exits without modifying `origin`.
- **The prompt:** One header line names the change (`<handle> v<n>`, or a plain branch) and its
  state as `·` clauses: its checks line, when read in time, and what stands in its way. The keys
  follow on the next line, such as `[a]pprove  [v]iew diff  [r]eject  [s]kip:`, each key in bold on
  a terminal. A change that cannot be approved says why in the header, such as
  `draft (its owner, alice, has not readied it)`, `withdrawn`, or `checks failed at <head>`, and
  `[a]pprove` is left out.
- **A change behind `main`:** A ready change whose head does not fast-forward from `origin/main` is
  offered the ordinary prompt, with `behind main (integrator merges)` in its header. The integrator
  applies the change's delta onto `main` as it stands. While the change's restack report is current
  and its `result` is `"conflict"`, the header says `conflicts with main (owner resolving)` instead,
  and `[a]pprove` is still offered.
- **A change that moves during review:** Before `[a]pprove` or `[r]eject` acts on a change with a
  record, `valley review` reads the change again (`status/standing.go`). When the change differs
  from what review showed, it prints one line and acts on nothing, unless the reviewer approves a
  new version it offers:
  - `<change> changed while you were reviewing: it was returned to draft (since <time>), so there is nothing to approve now. It comes back when it is ready again.`
  - `<change> changed while you were reviewing: it was withdrawn (since <time>), so there is nothing to approve.`
  - `<change> moved to v<n> while you were reviewing (<why>) · [a]pprove v<n>, [v]iew what changed since v<m>, [s]kip?`
  - `<change> landed as v<n> while you were reviewing; there is nothing left to approve.`

  `<time>` is the record commit's committer time in UTC, as `HH:MMZ` on the current day and
  `YYYY-MM-DD HH:MMZ` otherwise. Review never suggests `valley ready` for a change that is not
  ready; only `valley approve`, run by the change's owner, does.

  A new version v<n> is set against v<m>, the version shown (`status/carry.go`), as review sets a
  version against its approved one (`status/compare.go`), at `main`'s tip on origin. When the two
  have the same file delta, commit messages and authors, and the change's carry mode allows the
  landings between their bases, the answer carries: review prints
  `<change> moved to v<n> while you were reviewing. v<n> is v<m> rebased onto the new main with no other changes, so your approval covers it.`,
  with `v<n> makes the same changes as v<m> on the same main` as the reason when no landing lies
  between their bases. `[a]pprove` files v<m>'s head, the one shown, whose delta the integrator
  applies onto `main` as `main` stands. The verdict names v<n>, which lands, and gives its checks as
  the checks line reads them:
  `◐ <change> v<n>  approved · <k> checks running · lands when they pass` while the worker builds
  them, `✓ <change> v<n>  approved · checks passed · landing on main` once they pass, and
  `✗ <change> v<n>  approved · <k> of <required> checks failed` when one failed. A required
  `command` check, which no worker runs, gives
  `◇ <change> v<n>  approved · waiting for <k> checks (no worker building)` with
  `run: valley approve <change>`, which runs it here. Otherwise `<why>` says what holds it, and
  `[v]` pages the comparison of v<n> with v<m>:

  | `<why>`                                                                                    | `[a]pprove v<n>` offered |
  | ------------------------------------------------------------------------------------------ | ------------------------ |
  | `rebased onto main; its commit is unchanged, but main also edited 1 of its files (<path>)` | at once                  |
  | `a restack; carry mode <mode> holds it over what landed since`                             | at once                  |
  | `its commits changed (1 of 2)`                                                             | after `[v]`              |
  | `its commit messages or authors differ`                                                    | after `[v]`              |
  | `it could not be set against v<m>`                                                         | no                       |

  With `[a]pprove v<n>` offered after `[v]`, the page ends with `[a]pprove v<n>, [s]kip?`. `[a]`
  files v<n>'s head through the same approval attempt as `[a]pprove`, with that version and head.
  When the change moves again before it files, the approval is refused and review's prompt comes
  back. A review whose answer is `[r]eject` is offered no approval.

- **Inline review notes:** Pressing `v` inside `less` opens the diff buffer in `$EDITOR`. Any lines
  inserted by the reviewer are anchored to their file and new-side line number, appended to
  `$XDG_STATE_HOME/valley/notes/<branch>.md`, and printed at the end of the review.

#### The walk

`valley review` with no change walks the queue (`status/walk.go`). It reads the rows
`valley pending --all` lists under needs you, or `valley pending --repo <name>` with `--repo`, and
reviews each in landing order. A project that did not read, and a discovery failure that leaves the
walk with the current project alone, are printed as `✗` lines before the first step and again in the
summary.

```text
needs you (3, in landing order)

[1/3] guarded · kmkm v1 · checks 18/18
…the review of kmkm…

walked (3 of 3)
  ✓ guarded kmkm v1  approved
  ✓ guarded knkn v1  rejected · branch deleted
  ◇ open popo v1  skipped

still needs you (2): guarded knkn, open popo
```

- **Each step:** A header gives the step's place, the project, the handle and active version, the
  stack the change tops, and its checks as `valley pending` counts them. Then the review of that one
  change runs in the same process, with the walk's stdin, stdout and stderr, in the current
  checkout's top level, or in the cache clone the project is read through (see
  [Client state and cache files](#client-state-and-cache-files)). Every process the review starts
  runs there, unless it targets a tree of its own, with `GIT_DIR`, `GIT_WORK_TREE` and the other
  variables that select a repository removed for a cache clone. For a cache clone, the current
  checkout's `valley.principal`, `user.name` and `user.email` are appended to `GIT_CONFIG_COUNT`,
  `GIT_CONFIG_KEY_<n>` and `GIT_CONFIG_VALUE_<n>`, each only when the clone's own configuration does
  not set it. The review verifies transfer statements with the same known-signers file and
  integrator name as the walk's queue read.
- **A project that names another valley:** A step in a cache clone whose project's `main` names
  another valley than the current checkout's, or none, is not reviewed, since the walk trusts its
  own valley's integrator. It ends in `error`, with a reason that names both valleys' URLs, or says
  the project names none, and says to review it from a checkout of its own valley. Two URLs name one
  valley when they are the same, or when both publish the same `refs/the-valley/signers`. When
  `VALLEY_KNOWN_SIGNERS` or `VALLEY_INTEGRATOR_SIGNER` gives what to trust, every project is
  reviewed with it.
- **Outcomes:** Each step ends with one outcome, which the summary shows.

  | Outcome        | Summary                                                                    | Glyph |
  | -------------- | -------------------------------------------------------------------------- | ----- |
  | `approved`     | `approved`, `approved v<n>`, or `approved <handle> v<n>, a layer under it` | `✓`   |
  | `rejected`     | `rejected · branch deleted`                                                | `✓`   |
  | `kept`         | `kept · rejection not confirmed`                                           | `◇`   |
  | `skipped`      | `skipped`                                                                  | `◇`   |
  | `refused`      | `refused, then skipped`                                                    | `⊘`   |
  | `moved`        | `moved while shown`                                                        | `◇`   |
  | `not-reviewed` | `not reviewed · <reason>`                                                  | `⊘`   |
  | `interrupted`  | `interrupted`                                                              | `◇`   |
  | `error`        | `error`, or `error · <reason>`                                             | `✗`   |

  A step that ends in `error` does not end the walk.

- **Before the review shows anything:** It reads the change again. A change that landed, is not
  ready, or has no branch on `origin` prints `<handle> is not reviewed: <reason>` and the step ends.
  A change ready at another version or head prints
  `<handle> moved to v<n> since the queue was read`, and that version is reviewed.
- **Signals:** `SIGINT` (Ctrl-C) or `SIGTERM` during a step, including one sent to the walk's
  process alone, ends the step `interrupted`, once a pager or editor it runs has exited. The walk
  then prints the summary so far and exits `130`. Either signal between steps, or while a step
  cleans up, ends the walk the same way before the next step, once the step under way has ended as
  it would. During the queue's second read, either ends the walk with `130` once the read has ended.
  `SIGHUP` during a step ends the walk at once with `129`.
- **Summary:** One line per step in walk order, then the queue read again:
  `still needs you (<n>): <project> <handle>, …`, or `nothing needs you` when every project read.
- **An empty queue:** Prints `nothing needs you`, then `valley pending`'s counts of moving changes,
  drafts and branches no change is on, and exits `0`. When a project did not read, it prints the `✗`
  lines instead and exits `1`.
- **Exit status:** `0`; `1` when a step ended in `error` or a project did not read; `130` when
  interrupted; `129` when hung up during a step.

### `valley approve`

`valley approve` files a change's integration request without paging the diff. It reuses the
evidence `origin` already holds for the change's required checks, and runs and signs the `command`
checks. The new evidence goes with the request in one atomic push.

Without `--build-here`, a required `nix` check with no evidence `origin` holds does not stop the
approval. `approve` builds nothing for that check and files the request after the required `command`
checks pass and the remaining approval steps succeed. When evidence is published, an enabled
integrator considers the request again. Landing still requires the change to apply cleanly and carry
acceptable evidence for every required check. Whether a worker publishes depends on the worker
serving the project and building that version, and on its own evidence ref for the tree not existing
already. `--build-here` builds those checks on this machine instead.

```sh
valley approve kqxm
valley approve --head 99b5f2f7c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6 kqxm
valley approve --build-here kqxm
valley approve --approval-piv kqxm
valley approve [-v] [--head <sha>] [--build-here] [--approval-key <file> | --approval-piv] <change>
```

- **Arguments and flags:**
  - `<change>`: Change ID, handle, or branch name.
  - `--head <sha>`: Approves that exact commit. For a recorded change, `<sha>` must be one of the
    record's version heads (active or prior); without `--head`, `approve` prompts on a terminal to
    confirm the active version's head and title, and refuses off a terminal. For an unrecorded
    branch, `<sha>` (if given) must match `origin/<branch>`'s current tip.
  - `--build-here`: Builds the required `nix` checks that `origin` holds no evidence for on this
    machine, and publishes their evidence with the request.
  - `--approval-key <file>`: Signs the approval with this unencrypted OpenSSH `ssh-ed25519` key.
  - `--approval-piv`: Signs the approval with the key in a YubiKey's PIV slot: `VALLEY_APPROVAL_PIV`
    names the slot, `9c` when unset, and `VALLEY_APPROVAL_PIV_READER` the reader. The device asks
    for its PIN on the terminal and for a touch as the slot's PIN and touch policies say: a slot
    whose policies are `never` signs with neither. Selecting a slot requires no hardware key; the
    policy does, with `approval.hardware`, which accepts only a key `approval-signers-hardware`
    lists, one enrolled touch-always. Where this build has no PIV signer, on any platform but Linux,
    selecting a slot is refused: `hardware signing is not available on this platform`. A software
    key signs everywhere.

    A flag beats the environment (`VALLEY_APPROVAL_KEY`, or `VALLEY_APPROVAL_PIV` set), and naming
    both kinds at one level is refused. With neither, no key is selected.

- **Behavior:**
  - Requires the pushing SSH key's principal to hold the `approve` grant on the host (the grant that
    lets a principal approve, also accepted as `request`).
  - Refuses if the change record is `draft` or `withdrawn`, if the commits include a merge, if the
    head brings an unlanded version of another change that is `draft` or `withdrawn`, or if the head
    does not fast-forward from `origin/main` while bringing an unlanded lower change in a stale
    stack (instructing the user to run `valley rebase <change>` first).
  - Composes the verification policy from `origin/main` and the instance repository's
    `refs/heads/main`, and derives the required checks for `base..head`.
  - When a check is required, lists `origin`'s `refs/the-valley/attestations/<tree-digest>/*` for
    the head's tree and fetches the objects they name (`status/coverage.go`). It never counts a
    local attestation ref as evidence. A listing or a fetch that fails is refused, and nothing runs
    or is published.
  - Judges each required `nix` check by the note the integrator judges it by: the first note for the
    check, with the refs in byte order, that `attest verify` accepts under the `known-signers` file
    the host publishes at `refs/the-valley/signers`. It reads each note byte for byte. With no
    publication, nothing is reused.
  - Counts a note as accepted only when one of its verified signers counts in this project. That
    signer is not the publication's `integrator-name`, and the publication's `signer-projects` file,
    when there is one, lets it count in this project. The project is the last path segment of
    `origin`'s URL, without `.git`. A publication whose `signer-projects` is not a file, or does not
    read, is not used, so nothing is reused.
  - Reuses that note when it is pure evidence for the check's name and flake attribute, and records
    `passed`. When `VALLEY_KNOWN_SIGNERS` is set, `attest verify` must accept the note under that
    file too, by a signer that counts in this project, so a local file can narrow what is reused but
    never widen it. A `command` check is never reused.
  - Refuses when the note it judges a required `nix` check by verifies, counts in this project, and
    is not a pass of that check: the integrator judges the check by that note, so building it again
    changes nothing for the tree.
  - With `-v`, prints `reusing the evidence origin holds for <change> at <head>, tree <digest>:`,
    then one line per reused check naming its signer. For each check whose note it does not reuse,
    it prints the reason on `stderr`, for example
    `valley: not reusing code-build: the integrator judges it by <ref>:code-build/statement.note, and its predicate.result is "failed", not "passed"`.
  - Without `--build-here`, a required `nix` check with no evidence it reuses is not built.
    `approve` files the request with the evidence `origin` holds, once the required `command` checks
    pass and the remaining approval steps succeed, and exits 0. Missing signing credentials, a
    failed check, a record change, or a refused push still fail the attempt. It publishes no
    evidence for those checks. Its verdict says the approval is recorded and how many checks it
    waits for:

    ```text
    ◇ topic/x  approved · waiting for 1 check (no worker building)
      run: valley approve --build-here topic/x
    ```

    If the request passes the record gates, applies cleanly, and has no evidence that requires
    rejection, missing required evidence produces `stale` with reason `evidence`, and the request
    remains outstanding. The integrator decides it again whenever evidence arrives on `origin`;
    whether it then lands depends on those same conditions. An enabled worker serving the project
    attempts only a ready change's unlanded active version, and skips a tree whose evidence ref of
    its own lacks the check. A failed build publishes nothing. For an unrecorded branch, or for a
    version that is not the active one, `approve` says `(no worker building)` and offers
    `--build-here`. When a `command` check ran, `origin` holds this signer's evidence for the tree,
    so `--build-here` cannot add the missing checks to it: a plain branch is offered `valley ready`
    instead, which a worker builds, and a version that is not the active one `valley status`. For
    the active version of a ready change, the verdict reads
    `◐ <handle> v<n>  approved · lands when <k> checks pass (<passed>/<required> passed)`. The
    attempt's telemetry lists those checks under `missing` in `approve.coverage`, and ends with
    `approve.end` `filed`.

  - Runs every required `command` check, and with `--build-here` every other required `nix` check,
    with `attest run` in a temporary worktree, using `VALLEY_ATTEST_KEY` (and optional
    `VALLEY_ATTEST_NAME`). When every required check is reused, nothing runs and no signing key is
    needed.
  - Before running anything, refuses when `origin` already holds this signer's ref for the tree,
    `refs/the-valley/attestations/<tree-digest>/<key-hash>`. Approval pushes that ref holding only
    its own notes, and `origin` keeps every note a ref holds, so the new evidence would have nowhere
    to go.
  - Pushes the attestation refs stored for the tree (when checks ran) and
    `refs/the-valley/integration-requests/main/<request>` (leased on the prior request value) in one
    `git push --atomic`. When the request already names the head and there is no new evidence, it
    makes no push.
  - Ends with one verdict line (`✓`, `◐`, `◇`, `⊘`, or `?`), the change and what happened to it, and
    one indented `run:` or `see:` line only when the person must act. When the request already stood
    at the approved head and a re-read of `origin` fails or finds the request consumed meanwhile, it
    reports `?` (`approved · state unknown` or `approved · request consumed meanwhile`) rather than
    `not approved`. While checks run locally, one progress line redraws in place on a terminal (or
    prints a start line in a pipe) and shows a failed check's log tail on failure. `-v, --verbose`
    prints the reused signers, `attest run`'s `check` and `time` lines, and the `request`, `tree`,
    `evidence`, `reused`, `missing`, and `checks` summary.
  - Passes `--timings` to `attest run`, so each check that runs locally is logged to the local
    [timing log](#the-timing-log). The log is not evidence, and a log that cannot be written is a
    warning: approval continues.
  - With no approval key selected, ends with the line
    `no signed approval was written: no approval key is selected` after the verdict, and makes no
    other change to the steps above.
  - With an approval key selected (`implemented`):
    - Refuses a change with no recorded version, and a plain branch, and offers `valley ready`.
    - Before any check runs, reads `approval-signers`, `approval-signers-hardware` and `instance-id`
      from one tree of the host's `refs/the-valley/signers`. A publication that is missing, or whose
      files are missing or do not read, is refused. A software key must be listed in
      `approval-signers` under one principal, and in `approval-signers-hardware` under that
      principal when the composed policy sets `approval.hardware`.
    - After the checks pass, signs one
      [approval statement](#approval-statement-the-valleyapprovalv1): the published `instance-id`,
      the project as `origin`'s URL names it without `.git`, `main`, the change, the version and
      head approved, the change-record commit that version was first read from, the principal the
      key is listed under, and the time. A PIV key is held to the same lists once its slot is read.
      The note verifies under the signing key before anything is pushed.
    - Reads the publication's ref again just before the push, and refuses when it moved.
    - Pushes the note to `refs/the-valley/approvals/main/c-<change-id>` in the same atomic push,
      leased on the approval ref's prior value or its absence, and checks no ref ending in that
      name. A push the lease refuses says another approval of the change was published meanwhile.
    - Whatever stops the signing (an unlisted key, no device, no PIN, no touch, a note that does not
      verify, a moved publication) publishes nothing for the change: no request, no evidence, no
      note. `approve` never files unsigned or with another key instead.
    - The verdict opens `signed and approved`; `-v` adds the `approval` ref and the `signed` line:
      the principal, the key hash, and whether `approval-signers-hardware` lists the key.

    Landing does not check approval notes.

### `valley rebase`

`valley rebase` rebases a change and its entire underlying stack onto `origin/main`, pushes all
updated branches atomically, and records a new version on each rebased change.

```sh
valley rebase kqxm
valley rebase [--known-signers <file>] [--integrator-name <name>] <change>
```

- **Arguments:** `<change>` (Change ID, handle, or branch name). Any other argument is refused.
  `valley` fetches `origin` first, and a fetch that fails exits with git's status.
- **Flags:** `--known-signers <file>` and `--integrator-name <name>`, as for
  [`valley pending`](#valley-pending).
- **Behavior:**
  - Requires `git config valley.principal` whenever the stack contains a recorded change.
  - Captures one snapshot of `origin` and builds the stack of unlanded changes and branches beneath
    `<change>`. Commits at the bottom that have already landed on `origin/main` (`landed` or
    `landed-recorded`, its transfer statement verified as [`valley changes`](#valley-changes)
    verifies one) drop out automatically.
  - If the stack already fast-forwards from `origin/main`, changes nothing and exits `0`.
  - Refuses without changing anything if any layer in the stack is `draft` or `withdrawn`, has no
    recorded branch, has a missing or moved remote branch (`origin/<branch> != head`), shares a
    branch with another layer, contains a merge commit, or contains a version head of a non-ready
    change or a change outside the stack.
  - Rebases every layer bottom-first in a temporary worktree. On a merge conflict in any layer,
    aborts, pushes nothing, and prints the conflicting layer and file paths.
  - Publishes in two phases:
    1. One `git push --atomic` moving every layer's `refs/heads/<branch>` with `--force-with-lease`
       on the tips read in the snapshot.
    2. Bottom-first, adds a new version to each recorded change's
       `refs/the-valley/changes/main/<id>` just as `valley ready --if-active <old-head>` does. If
       any phase-2 record write fails, prints a manifest and the exact
       `valley ready --change <id> --head <new-sha> --if-active <old-sha> <branch>` command to
       finish it, and exits `1`.

### `valley checks`

`valley checks` composes the instance floor and project verification policy and prints the checks
required for the diff between two commits, along with the matched path classes and carry mode.

```sh
valley checks
valley checks --names --cost quick
valley checks --build [--wait <duration>]
valley checks [--schema <file>] [--instance <dir>] [--project <dir>] [--names [--cost quick|slow] | --json] [<base> [<head>]]
```

- **Arguments and flags:**
  - `[<base> [<head>]]`: `<head>` defaults to `HEAD`; `<base>` defaults to
    `git merge-base <target> <head>` where `<target>` is `origin/main` (falling back to local `main`
    only if `origin/main` does not exist).
  - `--schema <file>`: CUE verification schema file (default: `$VALLEY_POLICY_SCHEMA`,
    `$VALLEY_VERIFICATION_SCHEMA`, or `<repo-root>/schema/verification.cue`).
  - `--instance <dir>`: Directory of `*.cue` files for the instance floor. By default, read from
    `policy/instance/` at `origin/main` if present in this repository, or fetched from
    `refs/heads/main` of the repository URL named in `policy/valley` at `origin/main`.
  - `--project <dir>`: Directory of `*.cue` files for the project layer. By default, read from
    `policy/project/` at `origin/main` (or an empty `package verification` layer if
    `policy/project/` holds no `*.cue` files).
  - `--names`: Prints only the required check names, sorted, one per line.
  - `--cost quick|slow`: Requires `--names`; filters the `--names` output to checks with
    `cost: "quick"` or `cost: "slow"`.
  - `--json`: Prints the `valley-checks/v1` document ([architecture](architecture.md#policy)) in
    place of the report; it cannot be combined with `--names` or `--cost`.
  - `--build`: Asks the host's check worker to build the `nix` checks `HEAD` requires, and waits
    until `origin` holds evidence for every one ([check requests](architecture.md#check-requests)).
    It takes no flag other than `--wait` and no revision. It derives the checks as the worker does,
    against `main` as `origin` currently holds it. When no check is required, it passes at once.
    When `origin` already holds evidence approval would reuse for every check, it files nothing.
    Otherwise it first deletes any earlier requests from this worktree, each leased on its listed
    commit. It then files a check request for `HEAD` under `valley.principal`, follows the worker's
    telemetry (requiring the telemetry `observe` grant) only to know when to reread `origin`, and
    deletes the request on exit, leased on `HEAD`. A telemetry gap (a record reporting records
    dropped before it, or the host reporting records since the cursor are gone) ends nothing: the
    command rereads `origin`, never twice within three minutes, and keeps waiting. A follow refused
    because the principal is at its follow limit ([`valley telemetry`](#valley-telemetry)) also ends
    nothing: the command says so once, rereads `origin`'s evidence and its request's ref every three
    minutes, and tries to follow from where it stopped after each read. Until a follow is admitted,
    the wait ends if `origin` lists its request as gone or at another commit, as after a holder of
    the `approve` grant deletes it. Whenever a deletion is not confirmed—such as after a push that
    did not report success—it prints the leased `git push` command to delete the request. Only one
    `--build` runs at a time in a worktree, and it exits `130` when interrupted. It has two
    outcomes:
    - **passed** (exit `0`): its last read of `origin`'s evidence completes and covers every check.
    - **not established** (exit `1`, or `130` when interrupted): anything else. It says why it
      stopped (the time limit, a worker pass that ended, the worker's batch or publish for the tree,
      its request gone from `origin`, telemetry it could not read) and prints the `check.result`
      records the worker wrote for `HEAD`'s tree while it waited. These may belong to any batch for
      the tree, not this request, and after a gap it says they may be incomplete. For each failed
      check it prints the escaped, untrusted `error` and `build_error` its result records, if any,
      and `nix log <drv>` when its `drv` is a `.drv` path in `/nix/store`
      ([telemetry records](#telemetry-answers-valley-telemetryv1)); otherwise, with no `error`, it
      prints the `nix build` command that reproduces it. With any failed check it prints
      `see: valley telemetry read --source worker --logs · when nix log has none`: Nix holds no log
      for a check whose dependency failed to build, and the worker's output names that dependency.
      Evidence that does not count for a check is treated as no evidence, never a failure.
  - `--wait <duration>`: With `--build`, the maximum time the whole command takes, as a Go duration
    such as `30m` (default `2h`). When the limit expires, every program in its process group is
    killed, the request is deleted within a further 30 seconds, and the outcome is not established.
    The default outlasts a busy host's queue and one cold build of a large check set; shorten it
    when a caller would rather rerun than wait.
  - Limits of `--build`:
    - A helper that runs in a process group of its own, such as policy evaluation or some git reads,
      can outlive the time limit; the command still exits at the limit.
    - If the command itself is killed outright, its request stays on `origin`, and its child process
      may run on until its reads end.
    - A request left behind stays until deleted and counts toward the 32 a principal may hold. The
      next run in the same worktree deletes that worktree's leftovers, but a complete first read of
      the evidence passes without clearing them. List your own requests with
      `git ls-remote origin 'refs/the-valley/check-requests/<principal>/*'` and delete one with
      `git push --force-with-lease=<ref>:<commit> origin :<ref>`.
    - Lost telemetry never makes the command pass. A lost wake-up for published evidence is
      recovered by the next read, within three minutes. A lost failure record is not: when the
      stream loses both the end of a failed batch for `HEAD`'s tree and the end of its pass,
      evidence stays incomplete and the wait runs to `--wait`.
    - While the host refuses its follow, the command sees published evidence up to three minutes
      late, and sees a failed batch only if a follow is admitted while the stream still holds its
      records. A principal whose other follows keep every slot full therefore waits for a failure
      until `--wait`.
    - The command takes the host's word for a refusal: an answer shaped as a slot refusal keeps it
      waiting, up to `--wait`, and never makes it pass. A connection the host drops because its 16
      telemetry connections are open reads as an answer that did not end, and ends the wait as
      telemetry it could not read.
    - When several workers share one telemetry stream, another worker's pass that ends before this
      request's batch has started ends the wait as not established, because no record says which
      projects a pass read.
- **Behavior:** Reads all added, modified, deleted, renamed (both old and new paths), and copied
  paths from `git diff --no-relative --name-status -M -z <base> <head>`, matches them against
  `policy.classes` (and `policy.unclassified` when any path matches no class), probes whether each
  required check is `mandatory` (pinned by the floor) or `default`, resolves the strictest `carry`
  mode (`exact`, `same-class`, or `same-paths`) across matched classes, and prints the report
  without running any check. A layer's documents are the `*.cue` entries directly in its directory
  whose names do not begin with a dot. A glob matches bytes whatever the caller's locale, so `?`
  matches one byte, and lists sort bytewise.

### `valley plan`

`valley plan` renders the project's live plan graph (`refs/the-valley/knots`) as a milestone tree
followed by `waiting on you`, `in flight`, and `open residuals` sections.

```sh
valley plan
valley plan [--project <name> | --all] [--owner <principal>] [--json] [--known-signers <file>] [--integrator-name <name>]
```

- **Flags:**
  - `--project <name>`: Reads the plan graph of `<name>` on the same host (cannot be combined with
    `--all`).
  - `--all`: Reads the plan graph of every project listed at `refs/the-valley/projects` in the
    host's instance repository.
  - `--owner <principal>`: Overrides `git config valley.principal` when selecting which knots appear
    under `waiting on you`.
  - `--json`: Emits [`valley-plan/v1`](#valley-planv1) JSON.
  - `--known-signers <file>`, `--integrator-name <name>`: As for
    [`valley pending`](#valley-pending), for the changes listed as ready for approval.
- **Glyphs and sections:**
  - Root `outcome` knots (those with no `parent`) are milestones, showing descendant progress
    (`done/of` over non-abandoned descendants). Active non-outcome knots with no `parent` appear
    under `no milestone`.
  - State glyphs: `○` (`ready`), `◐` (`in-progress`), `⊘` (`blocked`), `◇` (`active`, such as an
    open `idea` or `question`, or an unclaimed `outcome` with children that is not itself ready),
    `✓` (`done`: `done`, `closed`, `graduated`, `answered`), `✗` (`abandoned`: `abandoned`,
    `discarded`, `superseded`, `dropped`).

### `valley knot`

`valley knot` reads and writes knots in the plan graph at `refs/the-valley/knots` on `origin`
without a local branch checkout or review step.

```sh
valley knot new outcome "Publish the CLI reference" --owner operator
valley knot <verb> [args] [--project <name>] [--json]
```

Every `valley knot` subcommand accepts `--project <name>` (to act on another project on the same
host) and `--json` (to emit
[`valley-knot/v1`, `valley-knots/v1`, `valley-knot-op/v1`, `valley-knot-log/v1`, or `valley-knot-schema/v1`](#valley-knot---json-valley-knotv1-valley-knotsv1-valley-knot-opv1-valley-knot-logv1-valley-knot-schemav1)).
All write subcommands require `git config valley.principal` and retry lease races up to 5 attempts
(`knot.Attempts = 5`). After a push whose outcome could not be determined, `valley knot` searches
the latest 64 commits (`knot.OpSearch = 64`) on `refs/the-valley/knots` for the operation's
`Valley-Op` trailer before retrying.

| Subcommand | Synopsis and contract                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| :--------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `new`      | `valley knot new <type> <title> [--parent <id>] [--blocked-by <id>]... [--owner <p>] [--target <project>] [--body -]`<br>Creates a knot of `<type>` (`outcome`, `bug`, `idea`, or `question`) in its initial active status (`open` for `outcome`/`bug`/`question`, `raw` for `idea`). Computes `<slug>` from `<title>` (up to 48 bytes) and derives `<id>` as `<prefix>-<first-7-hex-of-sha256(slug)>`; if `<id>` is already taken in the graph, appends `-2`, `-3`, … to `<slug>` (trimming the base slug to fit 48 bytes) until `<id>` is unused. `--blocked-by` and `--target` are valid on `outcome` and `bug` only. `--body -` reads Markdown body text from stdin.                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `show`     | `valley knot show <id> [--at <commit>] [--project <name>] [--json]`<br>Displays all fields, derived edges (`blocks`, `children`, `progress`, `claim`, `ready`, `waiting_on`, `cleared_by_ending`, `dangling`, `unresolved`), Markdown body, and comments for `<id>`. Each comment shows its ID (`<YYYYMMDDTHHMMSSZ>-<16-hex-op>`) and, if edited, when and by whom it was edited. `--at <commit>` shows `<id>` at `<commit>`. `<commit>` must be a full or abbreviated (at least 4 lowercase hex digits) object ID of the fetched tip of `refs/the-valley/knots` or one of its ancestors. Any other commit, or a knot that does not exist at `<commit>`, exits `1`. Even with `--at`, a claim's `age_seconds` and `stale` are computed against the current clock (`VALLEY_NOW` when set), and each `<project>:<id>` in `blocked_by` is resolved against that project's current tip.                                                                                                                                                                                                                     |
| `log`      | `valley knot log <id> [--project <name>] [--json]`<br>Lists every commit on `refs/the-valley/knots` that added, changed, or deleted `<id>`'s knot file or a file under `comments/<id>/`, newest first in topological order, down to and including the root commit. Each entry shows the commit ID, UTC committer time, committer name, `Valley-Op` operation ID, commit subject, and each touched file marked `added`, `changed`, or `deleted`. `knot.ParseCommit` reads the time, committer, and operation ID from the commit object.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `list`     | `valley knot list [--type <t>] [--status <s>] [--owner <p>] [--ready] [--project <name>] [--json]`<br>Lists knots matching all given filters. `--status` accepts `active`, `terminal`, or any status name (`open`, `in-progress`, `done`, `abandoned`, `closed`, `raw`, `exploring`, `adopted`, `graduated`, `superseded`, `discarded`, `answered`, `dropped`). `--ready` filters to active, unclaimed `outcome` or `bug` knots with no unresolved or active blockers.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `set`      | `valley knot set <id> <field>=<value>... [--if <field>=<value>]... [--force]`<br>Updates `status`, `title`, `source`, `owner`, `target`, or `graduated_into` (setting an optional field to `""` clears it; setting `status` on an `outcome` or `bug` to a terminal status also clears `claimed_by` and `claimed_at`). Uses compare-and-set on the initial values of modified fields across lease retries unless `--force` is passed. `--if <field>=<value>` requires `<field>` to equal `<value>` (accepting any of the 15 frontmatter fields, with list fields `blocked_by` and `changes` compared as comma-joined strings); exits `3` on conflict. Changing `title` keeps `<id>` and `<slug>` unchanged.                                                                                                                                                                                                                                                                                                                                                                                              |
| `link`     | `valley knot link <id> (--blocked-by <ref> \| --parent <id> \| --change <link>)... [--if <field>=<value>]...`<br>Adds one or more edges on `<id>`. `--parent <id>` sets `parent` to a local `outcome` (using compare-and-set on the old `parent`). `--blocked-by <ref>` adds a local `<id>` or cross-project `<project>:<id>` to `blocked_by` (on `outcome` or `bug`). `--change <link>` adds `valley:<project>/<change-id>` or `https://github.com/<org>/<repo>/pull/<n>` to `changes` (on `outcome`, `bug`, or `question`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `unlink`   | `valley knot unlink <id> (--blocked-by <ref> \| --parent <id> \| --change <link>)... [--if <field>=<value>]...`<br>Removes the specified `--blocked-by`, `--parent` (accepts `--parent <current-parent-id>` or `--parent=""`), or `--change` edges from `<id>`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `edit`     | `valley knot edit <id> --body - [--if <field>=<value>]...`<br>Replaces `<id>`'s Markdown body with text read from stdin (compare-and-set on the old body). Passing an empty stdin clears the body.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `comment`  | `valley knot comment <id> (-m <text> \| --body -) [--edit <comment-id>]`<br>Without `--edit`, adds a comment file at `comments/<id>/<YYYYMMDDTHHMMSSZ>-<16-hex-op>.md` with `author` set to `git config valley.principal`. `--edit <comment-id>` replaces the body of the comment at `comments/<id>/<comment-id>.md`. The comment keeps its `author` and path; `edited` is set to the current UTC timestamp (`RFC 3339`) and `edited_by` is set to `git config valley.principal`. A `<comment-id>` that does not match `<YYYYMMDDTHHMMSSZ>-<16-hex-op>` exits `2`. A `<comment-id>` not found on `<id>` (including one belonging to another knot) exits `1`. Edits use compare-and-set on the comment file's initial blob across lease retries and exit `3` on conflict. If the comment body already equals the new text, the command prints a note to `stderr` and exits `0`. The CLI does not check who may edit a comment; the host's hook admits an edit only from the comment's `author` or from a principal holding the `approve` grant (also accepted as `request`). Comments are never deleted. |
| `claim`    | `valley knot claim <id> --run <run-id> [--if <field>=<value>]...`<br>Claims an active, unclaimed `outcome` or `bug` for `<run-id>`, setting `claimed_by` to `<run-id>`, `claimed_at` to the current UTC timestamp (`RFC 3339`), and transitioning an `open` `outcome` to `in-progress`. If already claimed by the same `<run-id>`, prints a note to `stderr` and exits `0`; if `<id>` is not active or is an `idea` or `question`, exits `1`; if claimed by another run, exits `3`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `unclaim`  | `valley knot unclaim <id> [--if <field>=<value>]...`<br>Clears `claimed_by` and `claimed_at` on `<id>` (leaving `status` unchanged). Exits `3` if the claim changed concurrently before the release landed.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `schema`   | `valley knot schema [--json]`<br>Prints the knot types, statuses, fields, edges, and graph limits in human text or [`valley-knot-schema/v1`](#valley-knot---json-valley-knotv1-valley-knotsv1-valley-knot-opv1-valley-knot-logv1-valley-knot-schemav1) JSON.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |

### `valley tail` and `valley replay`

`valley tail` subscribes to NATS bus events, and `valley replay` publishes one `ref-updated` event
for every current ref in a git repository.

```sh
valley tail [subject]
valley replay [repo-dir]
```

- `valley tail [subject]`: Replaces itself with `nats sub <subject>` (default subject: `valley.>`),
  so signals and the exit status are `nats`'s. Uses `NATS_URL` or the active `nats` CLI context
  (default `localhost`).
- `valley replay [repo-dir]`: Iterates `git -C <repo-dir> for-each-ref` (default `<repo-dir>`: `.`)
  and publishes
  `{"event":"ref-updated","repo":"<repo>","ref":"<ref>","old":"0000...","new":"<sha>"}` to
  `valley.git.<repo>.ref-updated` for each ref, the payload the host's publisher hook builds.

### `valley flow`

`valley flow` runs `valley-flow`, the client that launches and follows agent runs (`flow/`).

```sh
valley flow [<args>]
```

- Replaces itself with `valley-flow` and passes every argument after `flow`, so the terminal,
  signals, and exit status are `valley-flow`'s. It looks for `valley-flow` on `PATH` alone, never
  beside its own binary: the installed `valley` is a wrapper, and `valley-flow` is installed and
  updated separately. The flake's `valley-flow` and `klaus` packages each install the same binary as
  both `valley-flow` and `klaus`.
- `valley-flow` runs in the environment the `valley` binary started in, less `VALLEY_VERSION`. That
  includes what the installed package's wrapper sets (its tools ahead on `PATH` and
  `VALLEY_VERIFICATION_SCHEMA`) and leaves out the git variables `valley` sets for its own git.
- It reads no checkout and fetches nothing, so it runs from any directory. It writes no command
  record.
- Every argument is `valley-flow`'s: `valley flow --help`, `valley flow <command> --help`, and
  `valley flow --version` are its help and version, while `valley --version` stays `valley`'s.
  `valley help flow` prints a short topic.
- The program names itself by the name it runs under: `valley flow` in its usage, help, and
  `--version` (`valley flow version <version>`) when run as `valley-flow`, and `klaus` when run as
  `klaus`.
- Without an executable `valley-flow` on `PATH` (relative entries do not count), it prints
  `valley: flow runs valley-flow, which is not on PATH` and exits `127`. When executing the
  `valley-flow` it found fails, it says why and exits `126`.

### `valley self-update`, `--version`, and `help`

`valley self-update` builds, smoke-tests, and installs the tip of a configured branch of the-valley
into the user's default Nix profile, while `--version` and `help` report the CLI stamp and usage.

```sh
valley self-update [-v] [--retry | --rollback | --pin | --unpin] [--repo <url>] [--branch <name>]
valley --version
valley help [<verb>]
```

- **`valley self-update` flags:**
  - `--repo <url>`: Source repository URL (`https://`, `ssh://`, `git://`, `file://`, absolute path,
    or `user@host:path` with characters in `[A-Za-z0-9._~/:@-]`), overriding
    `git config valley.selfUpdate.repo`. If neither is set, `self-update` is disabled and exits `0`.
  - `--branch <name>`: Branch to track, overriding `git config valley.selfUpdate.branch` (default
    `main`).
  - `-v`, `--verbose`: Prints status even when the installed `valley` is already at the branch tip.
  - `--retry`: Retries building the branch tip even if that exact commit already failed its build or
    smoke test.
  - `--rollback`: Reinstalls the previous store path recorded in
    `$XDG_STATE_HOME/valley/self-update.json` (running `--rollback` again switches back).
  - `--pin` / `--unpin`: Freezes or unfreezes the installed `valley` in
    `$XDG_STATE_HOME/valley/self-update.json`; while pinned, `valley self-update` exits `0` without
    building or installing.
- **`valley --version`:** Prints `valley <version>-<short-rev>` (with `-dirty` for a dirty build
  tree or `-unknown` when Nix had no commit rev) for the stamped package (`nix/packages.nix`), or
  `valley unstamped (built without the package's version stamp)` for any other build.
- **`valley help [<verb>]`** (also `valley -h`, `valley --help`, or `valley` with no arguments):
  Prints a one-screen command summary when called with no `<verb>`, or detailed usage for `<verb>`
  (`pending`, `changes`, `review`, `approve`, `rebase`, `status`, `ready`, `unready`, `withdraw`,
  `knot`, `plan`, `flow`, `checks`, `tail`, `replay`, `telemetry`, or `self-update`).
  `valley <verb> --help` and `valley <verb> -h` print the same per-verb help, except for `flow`,
  whose arguments are all `valley-flow`'s.

### `valley telemetry`

`valley telemetry` reads a valley host's diagnostics from a session, over SSH, with the key the
remote already uses (`implemented`). It shows what the host's components are doing and did: their
units' state, their own records of their work, and on request their output. It is diagnostics only.
Nothing it shows is evidence, and nothing reads it to decide anything.

```text
$ valley telemetry sources
valley-host at 2026-11-01T17:20:04.112Z (valley-telemetry/v1)

worker               active      a unit is running
  the check worker, and the attest runs its passes start; local
  valley-worker.service: activating/start since Sun 2026-11-01 17:19:51 UTC
  stream worker: records 1..212, newest check.build-start at 2026-11-01T17:19:58.020Z
  journal reaches back to 2026-10-25T03:00:01.000Z
...
$ valley telemetry read --source=worker --since=worker=0123456789abcdef:200
$ valley telemetry follow --seconds=120 --logs
$ valley telemetry --json snapshot
```

The operations:

- `sources`: every source the host declares, enabled or not, and its state.
- `snapshot`: the sources, with each producer's exported state and its open and latest runs.
- `read [--source=<name>] [--since=<cursor>] [--limit=<n>] [--logs]`: the records each stream holds
  after the cursor. Without a cursor, a stream's newest `--limit` records, 200 by default and 1000
  at most. With `--source`, also that source's systemd lifecycle from the journal: starts, exits,
  exit statuses and kills.
- `follow [--source=<name>] [--since=<cursor>] [--seconds=<n>] [--logs]`: records as they are
  stored, for `--seconds`, 60 by default and 300 at most. A heartbeat every 10 seconds carries the
  cursor. Without `--source`, a follow receives every stream, so a client that watches several
  streams holds one follow on the host.
- `flush`: send this workstation's spooled records now, each spool to its own destination (see
  [The telemetry spool](#the-telemetry-spool)).

A principal may have four follows, five bounded requests (`sources`, `snapshot`, and `read`), and
one `report` open on a host at once. Follows and bounded requests draw from separate pools, so a
principal's own follows never cause its reads to be refused. A request beyond its pool is refused,
naming the kind that is full, such as
`operator already has 4 follow requests open; try again when one ends`; once one ends, a new request
is admitted. Each principal can run three `valley checks --build` waits alongside a client following
every stream on one connection; a fifth concurrent follow is refused, and `--build` then waits by
rereading `origin`. The pools bound each principal, and the host's 16 telemetry connections bound
all principals together: one principal at every bound holds 10, and several principals' follows can
fill all 16. Until one ends, any further connection is dropped unanswered and reads as an answer
that did not end.

A `valley` command runs `ssh` for a telemetry request with `ForkAfterAuthentication=no`, which needs
OpenSSH 8.7 or later. On Linux, that `ssh` process ends with the command, however the command ends.
Elsewhere, an `ssh` process left behind, such as when a signal ends the command, ends when the host
ends the request or when ssh's keepalive gives up on a dead connection. A host that stalls while
still answering keepalives keeps it running: the client does not bound it. On Linux, the
`attest verify` a command runs to judge evidence also ends with the command, and the `git` and `cue`
that `attest` starts end with `attest`, however the parent ends; elsewhere each runs until its
verification finishes.

`--logs` adds output: the units' own journal lines, the tail of each stream's newest build logs, and
a workstation's `check.output` records. Every piece of it is a check's or a program's own text. It
is marked untrusted, and every control character in it is shown escaped, such as `\x1b`. Without
`--logs`, no such text is shown.

A read ends with a cursor, `stream=epoch:seq` for each stream, separated by commas. `--since` takes
it back to resume. A cursor older than what a stream still holds reads as a `retention` gap, and a
stream made again since reads as a `reset` gap. Either is said, and reading resumes at the oldest
record the stream holds.

The remote is the checkout's `valley.telemetry.remote`, else `origin`, or the one `--remote` names:
a remote's name, an `ssh://` URL, or `user@host:path`. Its URL is read and never run, so no
configured ssh command takes part; `ssh` resolves the host through its own configuration. A remote
that is not reached over SSH is refused.

`--json` prints the answer's `valley-telemetry/v1` lines as they come (see
[Telemetry answers](#telemetry-answers-valley-telemetryv1)). The text form shows the same lines. An
error, a refusal or an answer that did not end exits 1, and none of them reads as nothing to report.

Reading needs a key whose principal holds the host's `observe` grant. That grant is host-wide: the
shared units' logs span every project. A project's read consent does not imply it. Whether a host
serves telemetry, and to whom, is a `deployment choice` (`services.valley.telemetry`).

The command a session sends is `valley-telemetry <operation> [--flag=value]...`, with single spaces
and no quoting. The host's shell parses it whole and refuses anything else, including a path, a unit
name or a pattern. A refused command reaches nothing, not `git-shell` and not the collector.

### Internal verbs

`valley` has verbs for its own programs and checks, which are in neither the usage nor any help
topic ([`status/main.go`](../status/main.go)):

- `resolve <change>` prints the record or branch a name resolves to.
- `stack [--known-signers <file>] [--integrator-name <name>] <change>` lists the layers under a
  change.
- `checkline <change-id>...` prints what `valley review` shows of a change's checks; review runs it
  in the background while the operator reads.
- `style [--paged]` styles review's page for a terminal; review runs it in its pager.
- `work` is one pass of the check worker, which `valley-worker` runs.

### Platforms

The flake offers the client programs (`valley`, `valley-flow`, `approval`, `attest`, `identity`, and
`sigverify`, run on a person's or agent's own machine), `klaus` (a second package of `valley-flow`'s
program), and the formatter (`nix fmt`, `nix run .#fmt`) for `x86_64-linux` and `aarch64-darwin`.
Programs run only by a valley host or its web edge are offered for `x86_64-linux` alone; `sigverify`
is also offered for `aarch64-linux` (`implemented`, `flake.nix`). Checks compile and evaluate the
Darwin packages from `x86_64-linux` without running them ([Platforms](./architecture.md#platforms)).
On Darwin (`implemented`):

- Hardware signing with a YubiKey's PIV slot is unavailable, because the PIV signer is Linux C.
  Selecting a PIV slot for `valley approve` or `review`, or running `approval sign --piv`, is
  refused with `hardware signing is not available on this platform`. A software key signs.
- Child `ssh`, `attest`, `git`, and `cue` processes started by `valley` and `attest` do not end when
  their parent exits ([`valley telemetry`](#valley-telemetry)).
- `valley work` finds no memory limit, so a pass evaluates one batch at a time unless
  `--eval-budget` gives a budget.
- A check is built for the machine's own system, so `valley checks --build` and
  `valley approve --build-here` build a project's `aarch64-darwin` checks; the-valley defines none.

### Helper and host commands

The `valley` package, the NixOS host module, and the web publisher's module build the Go programs
that `valley` and `systemd` invoke ([`nix/packages.nix`](../nix/packages.nix)).

```sh
attest key --key ~/.ssh/valley-attest --name operator
valley-worker --repo the-valley --key ~/.ssh/valley-worker --name worker/attestations
```

- **`attest`** ([`attest/main.go`](../attest/main.go)): Composes, signs, stores, and verifies
  `the-valley/attestation/v1` notes and computes canonical digests. Exits `0` on success, `1` on
  verification or runtime failure, `2` on invalid flags.
  - `attest run [--repo <dir>] [--rev <rev>] [--check <name>[=<attr>]]... [--command <name>=<cmd>]... [--environment <name>] --key <path> [--name <name>] [--provenance <file>] [--schema <file>] [--system <system>] [--push <remote>] [--branch <ref> | --ref-only] [--timings] [--change <id>] [--change-version <n>] [--cost <name>=<class>]... [--telemetry <dir> [--telemetry-run <id>] [--project <name>] [--capacity <line>]] [--slots <n>] [--gc-roots <dir>] [--eval-reservations <dir> --eval-budget <bytes> [--eval-estimate <bytes>]] [--eval-peak <file>]`
    — prints a `time` line per check. `--timings` appends each check's timing to the
    [timing log](#the-timing-log); `--change`, `--change-version` and `--cost` supply the fields
    `attest` cannot read itself. `--push` publishes the branch and the ref in one atomic push, and
    `--ref-only` publishes the ref alone.
    - Runs every `nix` check first. Checks are evaluated together where possible. Any check whose
      derivation the shared evaluation does not return is evaluated individually.
    - Builds each derivation in a `nix build --no-link --print-out-paths <drv>^*` of its own. Up to
      `--slots` builds run at a time, and the nix daemon runs them side by side. Checks with the
      same derivation share its one build.
    - `--slots <n>` is the maximum number of concurrent `nix build` processes for distinct check
      derivations, at least 1. Checks with the same derivation share one process. Without it,
      `attest` runs one build per CPU it may run on (`runtime.NumCPU()`, which honours CPU
      affinity). The `run.start` telemetry record's `slots` is the number used.
    - The machine's `max-jobs` and `cores` settings apply within each build, not across them. So up
      to `--slots` check derivations build at once; each `nix build` may run up to `max-jobs` local
      derivation jobs, including dependencies.
    - Decides each `nix` check by its own build, as when checks were built one at a time. A check
      passed when its build succeeded. A check that failed keeps its own build's `stderr` as its
      log. When the build wrote nothing there, such as when `nix` could not start or was killed by a
      signal, the log is the error that ended the build. A build that prints other than one output
      path is an error, since a check attribute must produce exactly one.
    - `--gc-roots <dir>` keeps the outputs of the `nix` checks alive against the store's garbage
      collection. For every output path a check's build prints, whether nix built it or found it
      already valid, `attest` runs `nix-store --add-root <dir>/<basename> --realise <path>`. That
      makes a symlink named by the output's store path basename and registers it with the nix daemon
      as an indirect root, which a user who is not root may do. One output gets one root however
      many trees use it. Each run that uses an output makes its symlink afresh, so the symlink's
      modification time is the output's last use. A root that cannot be added is a warning and
      changes no check's outcome. Without `--gc-roots`, `attest` roots nothing, so the next garbage
      collection may delete what it built.
    - `--eval-reservations <dir>` admits the evaluation by memory, among the runs that share
      `<dir>`. `--eval-budget` is the memory, in bytes, that their evaluations may hold together.
      `--eval-estimate` is this evaluation's expected peak, in bytes; without it, the estimate is
      the whole budget. Before it evaluates the `nix` checks, `attest` makes a reservation in
      `<dir>`: a file named by its pid, holding its place in line and its estimate. The evaluation
      starts when its estimate plus the estimates of every reservation made before it fit the
      budget, or when no reservation was made before it. Otherwise it waits. Runs start in the order
      they asked, so a large evaluation is not passed over by small ones. One estimated at more than
      the whole budget starts only when no other is running, and runs alone. `attest` removes its
      reservation once the evaluation ends, before the first build, so the runs' builds still
      overlap. It holds a `flock` on its reservation until then. Each `nix` evaluation inherits the
      locked file, so the reservation is held while `attest` or any of its evaluations runs. On
      Linux each `nix` evaluation is also killed when `attest` dies. A reservation no running
      process holds does not count, so a run killed during its evaluation leaves nothing that counts
      once its evaluation is gone. A reservation file that is not a valid reservation for its pid,
      such as one with a negative estimate or place in line, does not count either. The next look
      removes both. When `attest` cannot make its reservation, or open or read the others, the run
      fails with an error before it evaluates anything. A check's time does not count the wait.
      Without `--eval-reservations`, `attest` waits for nothing.
    - `--eval-peak <file>` writes the evaluation's peak memory and its outcome to `<file>` once the
      evaluation ends, on one line, such as `734003200 ok`. The peak is the largest maximum resident
      set size, in bytes, of the `nix` evaluations the run made. The outcome is `ok` when every one
      of them succeeded, `killed` when a signal ended one, as the kernel's out-of-memory killer
      does, and `failed` otherwise. Only an `ok` peak is the evaluation's whole high-water mark.
    - A check that does not evaluate is an error for that check alone. Every other check is still
      built and reported. When the shared evaluation stops at an error nix cannot catch, such as a
      type error, each check is evaluated on its own.
    - Runs the `command` checks after the `nix` checks, one at a time, in the order given.
    - Prints each check's `check` and `time` lines, then the log of every check that failed, under
      `--- <name> ---` on `stderr`. Publishes nothing unless every check passed, and exits `1`.
  - `attest verify [--verdicts] --note <file> --known-keys <file> [--signer <name>]... [--schema <file>] [--repo <dir>] [--rev <rev>]`
    - With `--verdicts`, `--note` may be given more than once. Each note is checked as it would be
      alone, with the keys and the tree read once. The statements are vetted in one `cue vet`, and
      each alone again when that run fails, so a refusal reads as it would for that note alone.
      Nothing is printed until every note is checked; it then prints one line per note in the order
      given (`verdict <n> verified "<signer>"...` or `verdict <n> refused "<why>"`), followed by
      `end <count>`. Every value is a double-quoted Go string literal, so no embedded newline can
      start a new line. Exits `1` when any note is refused.
  - `attest digest [--repo <dir>] [--rev <rev>]` — prints `valley-tree-v1:<64-hex>`.
  - `attest inputs [--repo <dir>] [--rev <rev>] [--check <name>[=<attr>]]... [--system <system>]` —
    prints `<check> valley-inputs-v1:<64-hex> sha256:<64-hex-drv>` per check without building.
    - Exports the tree once and evaluates every check named in one `nix` evaluation, as `attest run`
      does. One check alone is evaluated on its own.
    - Prints one line per check on `stdout`, in the order given.
    - A check that does not evaluate ends the command. The lines of the checks before it are
      printed, its error goes to `stderr` as `attest: evaluating …`, and the exit status is `1`.
  - `attest render [<file>]` — renders statement JSON (or canonical statement text) on `<file>` or
    stdin to canonical statement text.
  - `attest sign --key <path> [--name <name>]` — signs canonical statement text on stdin into a
    note, or appends a signature line to an existing note on stdin.
  - `attest key --key <path> [--name <name>]` — prints the `<name>+<8-hex-hash>+<base64>` verifier
    key line.
- **`valley-worker`** ([`status/worker.go`](../status/worker.go)): One pass of the check worker (see
  [The check worker](architecture.md#the-check-worker)). It is `valley work`, wrapped with this
  flake's git, cue and `attest` and with `VALLEY_VERIFICATION_SCHEMA` set. It runs the machine's own
  `nix`. On a host, `services.valley.worker` runs it on a timer (see
  [NixOS host options](#nixos-host-options)).
  - `valley-worker --repo <name>... --key <path> [--name <name>] [--state <dir>] [--wake <dir>] [--slots <n>] [--batches <n>] [--interval <span>] [--keep-outputs <age>] [--eval-budget <size>] [--eval-share <fraction>]`
    — run in a clone of any project the host serves.
    - `--repo <name>`: A project to build evidence for, once per project. At least one is required.
      The worker builds evidence for no other project. To find a project other than its clone's own,
      it reads `policy/valley` on `origin`'s `main` and the instance repository's
      `refs/the-valley/projects`. When that `main` holds `policy/instance` and no `policy/valley`,
      `origin` is itself the instance repository. It can also fetch `main` of the owning valley a
      project's `policy/valley` names.
    - `--key <path>` and `--name <name>`: The worker's signing key and signing name, passed to
      `attest run`. The name defaults as `attest`'s does.
    - `--state <dir>`: The directory holding the lock, the record of failed batches and pushes and
      of check requests whose batch failed, the evaluation reservations and the record of evaluation
      peaks (default `${XDG_STATE_HOME:-$HOME/.local/state}/valley/worker`).
    - `--wake <dir>`: A wake directory (see
      [The worker's wakeups](architecture.md#the-workers-wakeups)). Before it reads anything, the
      pass takes `<dir>/lock` and renames `<dir>/due` to `<dir>/claimed`. While it runs, it looks
      for a new `due` every second, and claims it the same way before it reads every project again.
      When it ends, it removes `claimed` if every read covered every project and every failure it
      met was recorded. A pass that could not take the lock or rename `due` still reads and builds,
      and then exits `75` instead of `0` or `1`.
    - `--slots <n>`: The maximum number of concurrent `nix build` processes for distinct check
      derivations in one batch, passed to `attest run --slots`. Checks with the same derivation
      share one process. It is a positive integer. Without it, `attest`'s default applies. On a
      host, `services.valley.worker.buildSlots` sets it.
    - `--batches <n>`: The most batches the pass runs at once, a positive integer (default `1`). A
      batch is one `attest run` that builds the missing checks of one ready change, one follow run
      on `main`, or one check request. Batches overlap their builds, and their evaluations are
      admitted by the evaluation budget (`--eval-budget`). On a host,
      `services.valley.worker.batches` sets it.
    - `--interval <span>`: How often a pass whose batches still run reads every project again, as a
      systemd time span such as `1m`, `15s`, `5min`, `1h 30min` or `2months` (default `1m`). It
      reads every span a systemd timer reads, units and `infinity` included. A span under a second
      reads as a second. On a host, `services.valley.worker.interval` sets it.
    - `--keep-outputs <age>`: Keep the outputs of the checks the worker builds for `<age>` after
      their last use, a positive Go duration such as `168h`. The worker passes
      `attest run --gc-roots <state>/roots`, so every check output a batch builds or reuses has a
      root in `roots/` in the state directory. Once per pass, before its batches, the worker removes
      each symlink in `roots/` whose modification time is more than `<age>` ago. It removes only the
      symlinks; the store's own garbage collection frees the outputs later. Without
      `--keep-outputs`, the worker neither roots nor prunes anything. On a host,
      `services.valley.worker.keepOutputs` sets it.
    - `--eval-budget <size>` and `--eval-share <fraction>`: The evaluation budget, the memory the
      evaluations of the pass's batches may hold together. `--eval-budget` gives it as a size: a
      whole number of bytes, or one with a `K`, `M`, `G` or `T` suffix for powers of 1024, such as
      `12G`. Without it, the budget is `--eval-share` (default `0.6`) of the most memory the worker
      may use. That is the smallest `memory.max` of the worker's cgroup and its ancestors, and never
      more than the host's memory. On a host, the build slice sets that limit. The worker finds its
      cgroup in `/proc/self/cgroup` and the cgroup2 mount in `/proc/self/mountinfo`. A `memory.max`
      of `max`, or none, is no limit. When the limit cannot be found, because a file is missing or
      unreadable, no cgroup2 mount holds the worker's cgroup, or a `memory.max` cannot be read, the
      pass has no budget. It then evaluates one batch at a time, and says once, when it begins, why
      and how to set `services.valley.worker.evalMemoryBudget`.
      `services.valley.worker.evalMemoryBudget` and `evalMemoryShare` set these.
  - Each batch's evaluation is estimated, and admitted by the budget (`implemented`,
    `status/evalbudget.go`).
    - The estimate is the largest of the peaks the project's last five successful evaluations
      measured, which the pass keeps in `evaluations.json` in the state directory. A project with no
      peak yet counts as the largest peak recorded for any project, or as the whole budget when
      there is none, so its first evaluation runs alone.
    - An evaluation that failed or was killed stopped short of its high-water mark, so its peak is
      not kept. It makes the project's estimate unknown: the project's next evaluation counts as the
      whole budget, and runs alone, until one succeeds. An `attest` ended by a signal before it
      wrote its `--eval-peak` file counts as a killed evaluation.
    - The pass hands every `attest run` it starts `--eval-reservations <state>/evaluations`, the
      budget, the batch's estimate and an `--eval-peak` file, and records what `attest` writes there
      when the batch ends, whether it passed or not. A pass that found no budget hands each `attest`
      a budget equal to its estimate, so each evaluation runs only when no other is admitted.
    - An evaluation estimated at more than the whole budget cannot fit beside any other, so it runs
      alone. The pass says so for that batch, with the estimate, the budget and where the budget
      came from, and records a `capacity` telemetry record. Give the worker more memory, or a larger
      budget or share, to let it fit.
  - A pass is a loop. It reads every project, starts the batches it found, and reads every project
    again when a batch ends, when a wake mark arrives, and every `--interval` while batches run. It
    ends when no batch runs and a read finds nothing to start.
    - Each read queues one class of work, the first it finds of ready changes, follow runs and check
      requests, so changes waiting to land come first. A read reaches check requests only after
      every project's ready changes and follow run, when none needs a batch and no batch of theirs
      runs. A check request's batch runs to its end beside one that starts later.
    - It starts batches in the order their versions became ready. Change records carry no time, so
      this is the order in which the pass first saw each version ready. Versions first seen in the
      same read go by project name, then by change ID. Check requests go by the read that first
      listed each at its commit, then by project name, then by ref name.
    - One batch at a time builds the evidence for one attestation ref: the project, the tree and the
      worker's key hash. Changes whose heads hold the same tree share that batch. Right before a
      batch starts, the pass reads the head's evidence on `origin` and the refs stored locally
      again, so evidence that arrived since the last read is not built again.
    - When `origin` already holds the worker's ref for a head's tree and the ref lacks a check the
      head requires, the batch builds the checks it lacks and adds their notes to that ref
      (`attest run --push origin --ref-only`), keeping every note it holds. A check the ref holds a
      note for that does not count, as one for another attribute, is not built again.
    - A version that a later read does not find ready, or finds superseded, is dropped if its batch
      has not started. A batch that has started runs to its end, and its evidence is published,
      because it is about the head's tree.
    - The exception is a running batch whose version a read finds superseded, as a restack
      supersedes one, when no ready change's active version holds its tree. An approval lands the
      change as its active version stands, so that evidence would serve no landing. The pass stops
      the batch once it has read the project whole: it kills that `attest run`, whose `nix`
      processes die with it, and publishes nothing. The batch's `batch.end` says `cancelled`, with
      the reason. It is not a failure and does not back off. Its slot goes to the queue.
    - A check request's running batch is stopped the same way when a read lists its ref gone or
      naming another commit, unless a ready change's active version holds its tree.
    - When a batch ends, the pass starts the next queued batch at once, and reads every project
      again after that. So a version superseded since the last read can start a batch, which that
      read stops. A queued check request waits for that read instead, which finds any ready change
      or follow run that came meanwhile.
    - A failed batch or push is recorded in `failures.json` at once. When its wait ends while the
      pass is still busy, the pass's next read starts it again. A check request whose batch failed
      waits for no time: `failures.json` marks its ref with the commit it names, and no pass builds
      it again until a listing finds the ref gone or naming another commit. A new ref for the same
      commit builds at once. A request is marked the same way when the worker's ref for its tree on
      `origin` holds a note that does not count for every check it lacks, or when its commit shares
      no history with `main`, its checks do not derive, or its evidence does not read for what the
      commit holds, such as a submodule. The marker is read again each time the request is assessed.
    - Only a failed read of `origin` ends a read of every project. A ready change or follow run
      whose evidence does not read for what its head holds is said, and builds nothing, and leaves
      its project unread: no failure there is forgotten, no batch there is stopped, and its `main`
      tip is not recorded as quiet. While a project lists check requests, a failed push there is
      kept until its requests are read.
    - Stopping the unit stops the pass and every `attest` it started.
  - Prints lines of the form `<project>: <handle> v<n> at <short-head>: <what>` for the ready
    changes in a project whose policy at `main` loads, and
    `<project>: request <principal>/<worktree>/<attempt> at <short-commit>: <what>` for its check
    requests. A change it builds or publishes gets one line for each step, with what `attest run`
    prints between them. The lines of batches that run at once interleave; the worker's telemetry
    tells each batch's progress apart by its attest run. A line about how a change stands is not
    printed again in the same pass until the pass does something with the change. `<what>` is
    usually one of these. Errors print their own messages.
    - `requires no nix check`
    - `origin holds evidence for every nix check it requires`
    - `building <check>, <check>`, then what `attest run` prints, then `published <ref>`
    - `the batch for <handle> v<n> builds the same tree`, or
      `the batch for request <principal>/<worktree>/<attempt> builds the same tree`
    - `added <check>, <check> to <ref> on origin`, for a batch whose tree `origin` holds this
      worker's ref for, which adds the checks the ref lacks to it, as a follow run's does
    - `origin holds <ref>, this worker's evidence for its tree, with a note for <checks> that does not count, …`
    - `an earlier pass stored <ref>, and origin does not hold it`, then the line for publishing it
    - `its batch <checks> failed <n> times in a row, so it is not built again before <time>`
    - `the batch did not pass (<reason>); it is not built again before <time>`
    - `stopping the batch: v<n> supersedes it, and no ready change's active version holds its tree`,
      or for a request
      `stopping the batch: its ref names <short-commit> now, and no ready change's active version holds its tree`
      or `stopping the batch: its ref is gone, …`, then `the batch stopped; nothing is published`
    - `the batch did not pass (<reason>); it is not built again until its ref moves or goes`, and on
      later reads
      `an earlier batch for it did not end in evidence, so it is not built again until its ref moves or goes`,
      for a request
    - `<ref> is not a check request; one is refs/the-valley/check-requests/<principal>/<worktree>/<attempt>. Skipped.`
    - `<reason>, so it is not built until its ref moves or goes`, for a request whose commit cannot
      be read, and `its evidence could not be read, so nothing is built: <reason>` for a ready
      change or follow run
    - `publishing <ref> failed <n> times in a row, so it is not pushed again before <time>`
    - `could not publish <ref>; it is not pushed again before <time>`
  - A project with ready changes gets one line for the whole project instead when `origin` has no
    `main`, or when the policy at `main` does not load. Its changes are skipped. The line is
    `<project>: origin has no main to read the policy at, so nothing is built`, or
    `<project>: the policy at main did not read, so nothing is built: <reason>`.
  - A pass that finds the lock held prints
    `valley: another pass holds <state>/lock; waiting for it to end` on `stderr`, and waits.
  - Exits `0` when everything it tried succeeded, and `2` when `VALLEY_NOW` is not a time. It exits
    `1` for invalid flags, when a read of `origin` failed, and when anything else went wrong. A read
    of `origin` that fails stops the pass: it starts nothing more, lets the running batches end,
    publishes and records what they did, and then exits. A `failures.json` that cannot be read or
    does not parse is the exception: the pass prints
    `valley: <state>/failures.json does not read, so everything it held is tried again` on `stderr`,
    starts the record empty, and goes on.
- **`valleyhook`** ([`valleyhook/main.go`](../valleyhook/main.go),
  [`valleyhook/shell.go`](../valleyhook/shell.go)):
  - `valleyhook pre-receive --project <name> --policy <json-file> [--grants <file>]... [--known-signers <file>]... [--principal <name>] [--then <hook-file>]`
    — validates ref updates on stdin.
  - `valleyhook shell --converged <file> --expect <id> [--hold <file>] [--authorized-keys <file>]... -- [-c <command>]`
    — login shell for the `git` user on a valley host.
- **`valley-integrator`** (binary `integrator`; [`integrator/main.go`](../integrator/main.go)):
  - `integrator reconcile [flags]` and
    `integrator watch [--interval <duration>] [--woken-by <dir>] [flags]` — requires `--key`,
    `--known-signers`, `--schema` (default `$VALLEY_VERIFICATION_SCHEMA`), `--attest-schema`
    (default `$VALLEY_ATTEST_SCHEMA`), and either `--instance-repo` or `--instance` (optional flags:
    `--repo`, `--project`, `--name`, `--signer-projects`, `--instance-ref`, `--instance-policy`,
    `--project-policy`, `--event-schema`, `--bus`, `--publish-queue`, `--wake`,
    `--wake-floor-reader`, `--approval-signers`, `--approval-signers-hardware`, `--push-policy`,
    `--system`, `--interval`, `--now`).
  - `--approval-signers <file>`, `--approval-signers-hardware <file>` and `--push-policy <file>`
    name the [approval signers files](#approval-signers-files) and the project's push policy, the
    JSON file its pre-receive hook reads. The controller takes each as a path, makes it absolute and
    reads nothing from it, so a file not written yet is accepted. A controller given one absolute
    path for both approval signers files refuses to start. With `identity.enable` on, the host
    module passes the compiled approval signers files; it passes every controller its project's push
    policy, the same store file the hook reads (`implemented`).
  - `--woken-by <dir>` (`watch` only, Linux only): the controller's own wake directory. A pass
    starts soon after a writer creates the empty file `<dir>/due`, and once more right after any
    pass that lands something. `--interval` (default `15s`) is then the recovery pass: how long the
    controller waits after a pass when nothing starts one sooner. Without `--woken-by`, `watch`
    passes every `--interval`. `reconcile` refuses the flag.
  - Every `watch` takes an exclusive lock on the `--repo` directory before it sweeps or judges
    anything. A second `watch` over the same repository exits with an error before it does either.
  - `--wake <dir>` is output: after each landing, the controller creates `<dir>/due` for the check
    worker. `--wake-floor-reader <dir>`, repeatable, is output too: after a landing on
    `--instance-ref`, the controller creates `<dir>/due` for a controller that reads the floor. Only
    a controller whose `--repo` is its `--instance-repo` accepts it.
  - Each `watch --woken-by` pass prints `pass: <reason>` first, where the reason is `startup`,
    `due`, `timer`, `follow-up` or `watcher`. A `timer` pass that has nothing else to say prints
    nothing.
  - `--signer-projects <file>` restricts signers to projects. Each line names a signer, then the
    projects whose evidence it may sign, separated by spaces, as in
    `worker/attestations the-valley app`. A signer the file names counts only in the projects on its
    line. The project is the one the controller serves (`--project`, by default the repository's
    name). In any other project the controller reports that signer's evidence as
    `signed by no signer the integrator holds`. A line with a name and no project lets that signer
    count nowhere. A signer the file does not name counts wherever `--known-signers` lets it. Blank
    lines and lines that open with `#` are skipped. Every name and project is printable ASCII with
    no space. The controller reads the file once, at start. A file that cannot be read, names a
    signer twice, holds a word that is not printable ASCII, names a signer no verifier key can
    carry, or names the controller's own `--name` stops the controller before it judges anything.
    The controller's own signature never makes a check's attestation count. It countersigns the
    attestations a landing carried, and that vouches for the landing, not for the check. Another
    controller's signature counts like any signer's, so a host whose `--known-signers` holds another
    controller's key lists that controller's name in this file with no project.
  - `integrator publish-signers --instance-repo <dir> --known-signers <file> [--name <name>] [--signer-projects <file>] [--approval-signers <file>] [--approval-signers-hardware <file>]`
    — writes the signers publication, `refs/the-valley/signers`, into the instance repository: the
    known-signers file and the signing name (default `<hostname>/attestations`, as for `watch`).
    Given `--signer-projects`, the publication holds that file too, unless it is empty. It holds
    both approval signers files without their authority stamp line, each empty when its flag is not
    given, and the instance identity derived from the root commits of the instance repository's
    `refs/heads/main`, when there is one. Refuses a file that is not verifier keys, a name no
    verifier key can carry, a signer projects file the controllers would refuse, such as one that
    names `--name`, or a shallow instance repository, and writes nothing when the publication would
    not change. It reads the instance identity without fetching missing objects, so an instance
    repository that is a partial clone lacking the history of `refs/heads/main` fails publication.
    Publishes a file with no key in it. After each publication, reads every input again and
    publishes again until a reading matches what it published, so a change made up to its last
    reading is published by it; a change after that is published by the next run, which the next
    change to an input starts. Makes at most one publication more than the inputs that can change
    (the known-signers file, the instance's `main`, and each other file given), and fails if they
    are still changing then. Holds a lock in the instance repository from its first reading to its
    last, so runs at once take turns.
- **`valley-identity`** (binary `identity`; [`identity/main.go`](../identity/main.go)):
  - `identity compile --repo <dir> [--ref <ref>] [--dir <dir>] [--schema <file>] --known-signers <file> --authorized-keys <file> --grants <file> [--approval-signers <file>] [--approval-signers-hardware <file>] [--declared-keys <file>] [--now <YYYY-MM-DD>]`
    — compiles `identity/*.cue` from an instance repository tip into runtime files.
    `--approval-signers` and `--approval-signers-hardware` each write one of the
    [approval signers files](#approval-signers-files), and neither is written without its flag. Each
    opens with an [authority stamp](#authority-stamp).
- **`valley-restacker`** ([`restack/main.go`](../restack/main.go)):
  - `valley-restacker run --repo <url> --state <dir> --principal <name> --schema <file> [--interval <duration>] [flags]`
    — runs a write pass immediately and then waits `--interval` (default `15s`) after each pass
    before starting the next, until stopped. It holds the lock on `--state` for as long as it runs,
    including after a pass that ends at its `--timeout`. When a pass fails, `run` writes the error
    to stderr and doubles the wait before the next pass, from `--interval` up to `5m`, until a pass
    succeeds. It prints output only when a pass tries a write, whether or not origin takes it, or
    leaves a journal open.
  - `valley-restacker once --repo <url> --state <dir> --principal <name> --schema <file> [flags]` —
    runs one write pass. If `--state` holds a journal, the pass settles it first, then plans each
    family, adds the pass's writes to the journal, and pushes them (see
    [Publishing](architecture.md#publishing)). It reads a full snapshot of origin again before each
    phase, so a request pauses a family's versions only when that phase's snapshot shows it. Any
    family still open in the journal stays there, and any family in the new plan that shares a
    change or branch with it waits. Two families in the same plan that would otherwise be marked
    `restack` or `hold`, and that share a change or branch, also wait. For example, two ready
    changes on the same branch wait when they are captured as separate families. If the journal
    cannot be read or parsed, or belongs to another repository, target, or principal, the pass
    fails.
  - `valley-restacker once --report-only --repo <url> --state <dir> --principal <name> --schema <file> [flags]`
    — plans and builds a pass's writes in the scratch repository, decides the existing journal if
    `--state` holds one, and pushes nothing.
  - Shared flags:
    `[--target main] [--commit-name <name>] [--commit-email <email>] [--timeout <duration>] [--known-signers <file>] [--integrator-name <name>] [--signer-projects <file>] [--instance-repo <url> | --instance <dir>] [--instance-ref <ref>] [--instance-policy <dir>] [--project-policy <dir>] [--json]`.
    `--timeout` (default `10m`) bounds each pass. After a pass that ends at its timeout, `once` lets
    go of the lock on `--state`, while `run` keeps it and starts the next pass after the wait. If
    `--signer-projects` cannot be read or parsed, the pass fails; while it lists
    `--integrator-name`, transfer statements do not prove any landing. A pass remembers the transfer
    statements it verified in `valley/transfers` under its cache directory (`$XDG_CACHE_HOME`, else
    `$HOME/.cache`); the host module sets `HOME` to the state directory. With `--json`, a pass
    prints its `Plan` object: each family with its `action` (`leave`, `current`, `hold`, `restack`,
    or `wait`), `actions` (each write the pass tried, including those origin refused and those it
    did not push — `branches`, `version`, `report`, or `replacement` — and its result `pushed`,
    `refused`, `unknown`, or `unpushed`), and `pending` (what recovery last decided for a journal
    left open, or `null`).
  - The `--state` directory holds `binding.json`, `lock`, the scratch repository `scratch/`,
    `journal.json` while a journal is open, and `observations/<digest>.json` for the full
    observation of each report that omits truncated fields (see
    [What a pass builds](architecture.md#what-a-pass-builds)). The restacker never deletes files
    from `observations/`, and automatic cleanup is `not built`, so observation files accumulate
    without bound. To reclaim space, an operator removes old files manually, for example with
    `find <state>/observations -name '*.json' -mtime +90 -delete`. Deleting a file leaves any report
    that names it pointing to a missing path, so choose an age past which those reports do not
    matter.
- **`valley-web-publish`**
  ([`web/cmd/valley-web-publish/main.go`](../web/cmd/valley-web-publish/main.go)): One pass of the
  web publisher (see [Web export publisher](#web-export-publisher)). It is wrapped with this flake's
  `git`, `cue`, and `valley`, with `VALLEY_READ_SCHEMA` set to `schema/read.cue` and
  `VALLEY_IDENTITY_SCHEMA` set to `schema/identity.cue`. On a host, `services.valley.webPublisher`
  runs it on a timer (see [The web publisher's options](#the-web-publishers-options)).
  - `valley-web-publish --instance-repo <url> --instance <name> --destination <name> --host <file> (--receiver <url> --receiver-token <file> | --out <dir>) [--principals <file>] [--state <dir>] [--read-schema <file>] [--identity-schema <file>] [--registry-ref <ref>] [--registry-dir <dir>] [--recheck <duration>] [--policy-only] [--max-bundles <size>] [--max-storage <size>]`
    - `--instance-repo <url>`: An absolute local path to the instance repository. It is the `origin`
      of the publisher's own bare repository, and the CLI discovers projects and signers through it.
      Its `main` must hold `policy/instance` and no `policy/valley`. `<url>` must hold no `#`, no
      control character, and no space at either end, because `policy/valley` cannot name such a URL.
    - `--instance <name>`: The instance the manifest names. The export key signs under
      `<name>/web-export`.
    - `--destination <name>`: The receiver the manifest is for. It is also the destination of the
      `edge-read` boundary whose read grants decide what each reader, `anyone` or a named principal,
      may read there.
    - `--host <file>`: Path to the `cue export` JSON of the host declaration under
      `schema/valley.cue`. The publisher reads the declared groups and each project's `group`, web
      `name`, `formerNames`, and short `aliases` to build web URLs (see
      [Groups and web URLs](./architecture.md#groups-and-web-urls)). It decodes the file with
      `exactjson`, which refuses unknown keys and duplicate keys in the same object. Before any pass
      runs, it checks that the document is a JSON object, that `projects` and `groups` are present
      and non-`null` objects, that every project and group entry is non-`null`, and that every
      project identifier is a valid project name. It also refuses a declaration whose names collide
      or that names an undeclared group (`export.CheckNames`). A project in no group is not
      exported.
    - `--receiver <url>`: The receiver's base URL, `http` or `https`, with no user, query, or
      fragment. The upload's paths are appended to it.
    - `--receiver-token <file>`: Path to the file holding the receiver's bearer token, sent in every
      upload request's `Authorization` header. The file must contain one line of 32 to 256 visible
      ASCII characters, matching the receiver's `--token-file`. Required with `--receiver` and
      refused with `--out`.
    - `--out <dir>`: Write the authorization and the export to `<dir>` instead of sending them.
      `<dir>` must not exist or must be empty. Pass either `--receiver` or `--out`.
    - `--principals <file>`: The display mapping, a JSON object from each principal's name to the
      name an export shows. Without it, every principal is shown as `contributor`.
    - `--state <dir>`: The state directory (default
      `${XDG_STATE_HOME:-$HOME/.local/state}/valley/web-publish`).
    - `--read-schema <file>`: The read policy schema, `schema/read.cue` (default
      `$VALLEY_READ_SCHEMA`).
    - `--identity-schema <file>`: The identity registry schema, `schema/identity.cue` (default
      `$VALLEY_IDENTITY_SCHEMA`).
    - `--registry-ref <ref>`: The full ref name in the instance repository whose tip carries the
      identity registry (default `refs/heads/main`). The pass resolves `<ref>` once by that exact
      name with `git show-ref` and reads the registry from the commit it points to. When `<ref>` is
      not `refs/heads/main`, an instance repository without it has no registry, so every project is
      private, even if a branch with a suffixed name such as `refs/heads/refs/heads/registry`
      exists. An instance repository without `refs/heads/main` is not an instance repository, so the
      pass aborts instead of building an empty export.
    - `--registry-dir <dir>`: The identity registry's directory in that commit (default `identity`).
    - `--recheck <duration>`: How long an acknowledgement from the receiver is trusted (default
      `1h`).
    - `--policy-only`: Run only the policy path: check the policy, sign an authorization, and send
      it. It reads no plan, knot, or bundle and takes only the authorization lock, and with
      `--links` the links lock, so a stalled content pass never holds it up. Requires `--receiver`.
    - `--max-bundles <size>`: The most the bundles of one export may hold together (default `1G`).
    - `--max-storage <size>`: The most the state directory and the caches may hold (default `16G`).
    - A `<size>` is a number of bytes, or a number followed by `K`, `M`, `G`, or `T` for KiB, MiB,
      GiB, or TiB.
  - Prints
    `valley-web-publish: the receiver stored authorization <sequence>: <project> to <readers>; ...`
    once the receiver stores the pass's authorization (for example,
    `app to alice, anyone, operator; site to anyone`). When the authorization carries links, the
    line appends `; <n> read links`. When it names no projects, the line prints
    `no project may be read` in place of the project list. A content pass then prints
    `valley-web-publish: exported: <projects>; not exported: <projects>`, followed by one line
    stating what it did. Warnings and CLI error output go to `stderr`.
  - When the full authorization is over the size limit, the pass sends the bounded fallback in its
    place, prints `valley-web-publish: pending: <project> to <readers>; ...; <n> read links` after
    the stored line, and fails before any content work with an error that begins
    `the authorization is too large to send`. A project with more than four pending readers is shown
    as `<project> to <n> readers`. A read link the fallback does not carry stays `pending` in
    `link list`.
  - When the fallback is itself over the size limit, the pass restricts it until it fits and prints
    `valley-web-publish: dropped: <project> to <readers>; ...; <n> read links` after the pending
    line, in the same form. The pass prints the `pending` and `dropped` lines and names both in its
    error even when writing to `--out` or when sending the authorization fails. When the receiver
    refuses a fallback as `replayed` or `stale-basis`, the pass prints that fallback's `pending` and
    `dropped` lines before rechecking the policy. If a later attempt then fails — even before
    signing — the pass's error still names what the refused fallback left pending and dropped.
  - Exits `0` when the pass sent its authorization and uploaded the export, found no content to
    send, or wrote `--out`. It exits `1` when the pass failed, and `2` for invalid flags. When a
    content pass fails, it has already sent its authorization. A content pass that fails before its
    upload sends no content; one that fails during its upload may have sent some bodies, and the
    receiver activates nothing until a commit succeeds.
- **`valley-read-coverage`**
  ([`readaccess/cmd/valley-read-coverage/main.go`](../readaccess/cmd/valley-read-coverage/main.go)):
  Evaluates the two read-access consents for `<principal>` at `<destination>` and lists each project
  that lacks either consent (see [Read policy](#read-policy-schemareadcue)). It reads the registry
  at the instance repository's `--registry-ref` and each project's `policy/read` at its `main`, and
  modifies nothing. It is wrapped with this flake's `git` and `cue`, with `VALLEY_READ_SCHEMA` and
  `VALLEY_IDENTITY_SCHEMA` set to the two schemas.

  ```sh
  valley-read-coverage --instance-repo /srv/git/valley.git --destination example.org --reader operator
  ```

  ```text
  docs: no project consent (its main holds no policy/read)
  site: no project consent (its policy/read does not name operator)
  operator may read 2 of 4 projects at example.org
  ```

  - `valley-read-coverage --instance-repo <dir> --destination <name> --reader <principal> [--registry-ref <ref>] [--registry-dir <dir>] [--read-schema <file>] [--identity-schema <file>]`
    - `--instance-repo <dir>`: An absolute local path to the instance repository. Its
      `refs/the-valley/projects` lists the projects. Each project's repository sits beside it, named
      `<project>.git` when `<dir>` ends in `.git`, and `<project>` otherwise.
    - `--reader <principal>`: The principal to check, or `anyone` for a reader with no credential.
    - `--registry-ref`, `--registry-dir`, `--read-schema`, `--identity-schema`: Same as for
      `valley-web-publish`. Pass the same `--registry-ref` that the host configures for the identity
      compiler so the report reads the same registry ref as the publisher.
  - Prints one line for each project where `<principal>` lacks a consent: `no project consent` when
    the project has no `main`, no valid `policy/read`, or a `policy/read` that does not name
    `<principal>`, and `no instance grant` when no read grant for `<principal>` at `<destination>`
    covers the project with the identity its policy declares. If a project has no valid policy, it
    has no identity, so a grant counts when it covers `"all"` or names the project. The final line
    prints `<principal> may read <readable> of <total> projects at <destination>`.
  - Exits `0` when it read every project (whether or not any project lacks a consent), `1` when a
    repository or schema could not be read, and `2` for invalid flags.

---

## Environment variables and configuration

`valley` and its helpers read five `valley.*` git configuration keys, environment variables for
signing and schema paths, and local state and cache files.

### Git configuration

Configure your principal name in each project clone, and optionally configure `self-update` in your
global git config.

```sh
git config valley.principal operator
git config --global valley.selfUpdate.repo git@valley.example:the-valley
git config --global valley.selfUpdate.branch main
```

| Git config key             | Scope               | Read by                                                                             | Meaning                                                                                                                                                                                                                                             |
| :------------------------- | :------------------ | :---------------------------------------------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `valley.principal`         | repo or global      | `ready`, `unready`, `withdraw`, `rebase`, `knot` (writes), `plan`, `checks --build` | The principal name your SSH key authenticates as on the host. Required for writing change records (`owner` / `uploader`), knots (`created_by`, `author`, commit `Committer`) and check requests, and used as the default operator in `valley plan`. |
| `valley.selfUpdate.repo`   | global (`--global`) | `self-update`                                                                       | Default repository URL for `valley self-update` when `--repo` is not passed.                                                                                                                                                                        |
| `valley.selfUpdate.branch` | global (`--global`) | `self-update`                                                                       | Default branch name for `valley self-update` when `--branch` is not passed (defaults to `main`).                                                                                                                                                    |
| `valley.telemetry`         | repo or global      | `approve`, `review`                                                                 | `true` records approve's steps and its checks' progress in the telemetry spool and sends them to the host ([The telemetry spool](#the-telemetry-spool)). Off by default.                                                                            |
| `valley.telemetry.remote`  | repo or global      | `telemetry`, `approve`, `checks --build`                                            | The remote telemetry is read from and sent to. Defaults to `origin`.                                                                                                                                                                                |
| `pager.diff`, `core.pager` | repo or global      | `review`                                                                            | Diff renderer used as `less`'s input preprocessor when `valley review` pages a diff (`git var GIT_PAGER` fallback).                                                                                                                                 |

### Environment variables

The client verifies recorded landings with the signers the host publishes, so it needs no setting
for them. Set `VALLEY_KNOWN_SIGNERS` and `VALLEY_INTEGRATOR_SIGNER` only to use other values. Set
`VALLEY_ATTEST_KEY` (and `VALLEY_ATTEST_NAME`) to sign check evidence during approval.

```sh
export VALLEY_KNOWN_SIGNERS="$HOME/.config/valley/known-signers"
export VALLEY_INTEGRATOR_SIGNER=integrator
export VALLEY_ATTEST_KEY="$HOME/.ssh/valley-attest"
export VALLEY_ATTEST_NAME=operator
```

| Environment variable                 | Read by                                                                                                          | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| :----------------------------------- | :--------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `VALLEY_KNOWN_SIGNERS`               | `status`, `changes`, `pending`, `rebase`, `plan`, `approve`                                                      | Path to the `known-signers` file of verifier keys used to verify the integrator's transfer statement on recorded (`landed-recorded`) landings. `--known-signers` takes precedence over it, and it takes precedence over the `known-signers` file the host publishes at `refs/the-valley/signers`. With neither of the three, recorded landings cannot be verified and report as `uncertain`. `approve` and `[a]pprove` reuse evidence from `origin` only when its note verifies under the file the host publishes, and also under this file when it is set: here it can narrow what is reused, never widen it. |
| `VALLEY_INTEGRATOR_SIGNER`           | `status`, `changes`, `pending`, `rebase`, `plan`                                                                 | The signing name (`<signer-name>`) the host's integrator signs transfer statements under. `--integrator-name` takes precedence over it, and it takes precedence over the `integrator-name` the host publishes. A file that cannot be read, does not read as verifier keys, or holds no key under the name is reported on `stderr`, and no statement is verified.                                                                                                                                                                                                                                               |
| `VALLEY_ATTEST_KEY`                  | `approve`, `review` (`[a]pprove`)                                                                                | Path to the OpenSSH `ssh-ed25519` private key passed to `attest run --key` whenever a required check has to run, because `origin` holds no evidence `approve` can reuse for it.                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `VALLEY_APPROVAL_KEY`                | `approve`, `review` (`[a]pprove`)                                                                                | Path to the unencrypted OpenSSH `ssh-ed25519` key an approval is signed with. Selects that key unless a flag selects another; set together with `VALLEY_APPROVAL_PIV`, it is refused.                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `VALLEY_APPROVAL_PIV`                | `approve`, `review` (`[a]pprove`)                                                                                | The YubiKey PIV slot an approval is signed with, such as `9c`. Setting it selects that slot, unless a flag selects another key; `--approval-piv` signs on it, or on `9c` when unset.                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `VALLEY_APPROVAL_PIV_READER`         | `approve`, `review` (`[a]pprove`)                                                                                | Signs on the first smart-card reader whose name holds this text; any reader when unset.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `VALLEY_ATTEST_NAME`                 | `approve`, `review` (`[a]pprove`)                                                                                | Signer name passed to `attest run --name` (when unset, `attest` defaults to `<hostname>/attestations`, or `localhost/attestations` if `os.Hostname` fails).                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `VALLEY_VERIFICATION_SCHEMA`         | `checks`, `approve`, `review`, `integrator`, `valley-restacker`                                                  | Path to `schema/verification.cue`. Set automatically by the Nix wrapper, `valley-worker`'s included; falls back to `<repo>/schema/verification.cue` for a `valley` run outside its package.                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `VALLEY_ATTEST_SCHEMA`               | `attest`, `integrator`                                                                                           | Path to `schema/attestation.cue`, set by the Nix wrapper.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `VALLEY_EVENT_SCHEMA`                | `integrator`                                                                                                     | Path to `schema/events.cue`, set by the Nix wrapper.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `VALLEY_IDENTITY_SCHEMA`             | `identity`                                                                                                       | Path to `schema/identity.cue`, set by the Nix wrapper.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `VALLEY_NOW`                         | `knot`, `plan`, `valley-worker`                                                                                  | Optional UTC timestamp in `RFC 3339` format (`YYYY-MM-DDTHH:MM:SSZ`) overriding the system clock for knot `created` dates, comment stamps, comment edit times, claim timestamps, claim age calculations, and the check worker's waits after a failed batch. Invalid values exit `2`.                                                                                                                                                                                                                                                                                                                           |
| `VALLEY_TELEMETRY_DIR`               | `valley-worker`, `integrator`                                                                                    | Host-side: the directory a producer exports its telemetry to, set by the NixOS module ([Telemetry](architecture.md#telemetry)). Unset, the producer records nothing.                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `VALLEY_REPOSITORY`, `VALLEY_COMMIT` | the service an `onMain` binding starts                                                                           | Host-side: the repository whose `main` moved and the full commit it names, in the environment file the service's first `ExecStartPre=` writes as root, from the commit the binding's bridge requested ([A host's own unit when main moves](architecture.md#a-hosts-own-unit-when-main-moves)).                                                                                                                                                                                                                                                                                                                 |
| `VALLEY_REVIEW_CHECKS_WAIT`          | `review`                                                                                                         | Whole seconds `valley review` waits, at most, for a change's checks line before the prompt (default `0`: it does not wait). The line takes about as long to read as `valley pending --checks` takes for one project, so a prompt that follows a short diff right away shows it only with a wait of a few seconds.                                                                                                                                                                                                                                                                                              |
| `VALLEY_VERSION`                     | `valley`, `self-update`                                                                                          | Package stamp (`<version>-<rev>`) the stamped `valley` package sets. `valley` takes it as it starts and unsets it, so programs it starts do not inherit it; `--version`, `self-update` and telemetry read the stamp taken.                                                                                                                                                                                                                                                                                                                                                                                     |
| `VALLEY_PRINCIPAL`                   | `valleyhook shell`, host `pre-receive` wrapper                                                                   | Host-side environment variable set by `valleyhook shell` after looking up the key named in `SSH_USER_AUTH` against the host's `authorized_keys` files. Any client-supplied `VALLEY_PRINCIPAL` or `GIT_*` environment variable is stripped by `valleyhook shell` before `git-shell` runs.                                                                                                                                                                                                                                                                                                                       |
| `SSH_USER_AUTH`                      | `valleyhook shell`                                                                                               | Path to the file written by OpenSSH `sshd` (`ExposeAuthInfo yes`) containing the public key that authenticated the SSH session.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `XDG_STATE_HOME`                     | `review`, `approve` (via `attest run --timings`), `self-update`                                                  | Base directory for persistent client state, and for the check worker's (defaults to `~/.local/state`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `XDG_CACHE_HOME`                     | `pending`, `changes`, `status`, `review`, `rebase`, `stack`, `plan`, `knot`, `valley-worker`, `valley-restacker` | Base directory for cached cross-project clones, and for the transfer statements a read verified (defaults to `~/.cache`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `EDITOR`                             | `review` (via `less`)                                                                                            | Editor invoked when pressing `v` while paging a diff in `valley review`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `GIT_PAGER`, `PAGER`, `LESS`         | `review`                                                                                                         | Pager and diff-renderer environment variables read by `valley review` (`LESS` defaults to `FRX` when unset).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `NO_COLOR`                           | `pending`, `plan`, `approve`, `review`                                                                           | When set to a non-empty value, disables ANSI bold and color sequences on terminal output.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `NATS_URL`                           | `tail`, `replay` (via `nats`)                                                                                    | NATS server URL used by the `nats` CLI when streaming or replaying bus events.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |

### Client state and cache files

The client stores review notes, check timings and `self-update` state under `$XDG_STATE_HOME`,
cached multi-repository clones under `$XDG_CACHE_HOME`, and tab-completion handles inside the local
git directory:

- `${XDG_STATE_HOME:-$HOME/.local/state}/valley/notes/<branch>.md`: Markdown review notes captured
  by `v` in `valley review`.
- `${XDG_STATE_HOME:-$HOME/.local/state}/valley/timings.jsonl`: How long each check took when
  `valley approve` ran it, one JSON line per check (see [The timing log](#the-timing-log)).
- `${XDG_STATE_HOME:-$HOME/.local/state}/valley/self-update.json` and `self-update.lock`: Installed
  store paths, commits, pin flag, last failure record, and lock file for `valley self-update`.
- `${XDG_STATE_HOME:-$HOME/.local/state}/valley/worker/lock` and `failures.json`: The check worker's
  lock, and its record of failed batches and pushes (`--state` names another directory). The record
  holds `projects`, by project name, each a map from `build <tree digest> <check>,<check>` or
  `push <object ID>` to `failures`, how many times in a row it failed, and `retry`, the time before
  which it is not tried again. Beside it, `main.json` holds `projects`, by project name, each the
  `tip` of `main` on which a pass found no follow run to start and, when the follow run waits out a
  failure, that failure's key as `wait`. A pass that finds the same tip, with that wait not over,
  reads neither the policy nor `main` for a project with no ready change. Deleting it costs one read
  of each project's `main`.
- `${XDG_CACHE_HOME:-$HOME/.cache}/valley/repos/<16-hex-url-hash>-<project>`: Cached non-bare git
  repositories (`git init --quiet` with no working tree checkout) fetched when `--all`, `--repo`, or
  `--project` reads another project on the host. A clone is made in a temporary directory beside it
  and renamed into place, so a making that is interrupted leaves no clone. A clone whose
  configuration names no origin is set aside and made again. The check worker keeps the attestation
  refs it stores in the clone it reads a project through.
- `${TMPDIR:-/tmp}/valley-known-signers-*`: A copy of the `known-signers` file the host publishes,
  for the snapshot to read. It exists only while a command that verifies a transfer statement runs.
- `${XDG_CACHE_HOME:-$HOME/.cache}/valley/transfers/`: What the client verified, kept between
  commands. `trees/<tree id>` holds `valley-tree-v1 <tree id> <digest>` and a line with that line's
  SHA-256. `landings/<sha256>` holds the text naming a transfer statement that passed every content
  check, named by its SHA-256: the checks' version, and the SHA-256 of the note, the landing commit,
  the head, the request name and the signing key, one per line. Nothing prunes it. Each entry is
  under 400 bytes.
- `<git-dir>/valley-check-request` and `valley-check-request.lock`: The worktree token of the check
  requests `valley checks --build` files from this worktree, made on first use, and the lock a run
  holds while it files, waits on, and deletes its request.
- `<git-common-dir>/valley/handles`: Tab-separated list (`<handle>\t<state>\t<branch>\t<title>`) of
  unlanded `ready` and `draft` changes in the current repository, written by `valley pending` and
  `valley changes` and read by [`completions/_valley`](../completions/_valley).

### The timing log

The timing log records how long each check took when `valley approve` ran it. It is a local
measurement for the operator, and it is not evidence: nothing signs it, stores it at a ref, or
pushes it, and nothing reads it to decide anything (`implemented`).

```text
$ tail -n 1 ~/.local/state/valley/timings.jsonl
{"time":"2026-10-20T12:01:43.601Z","repository":"ssh://valley.example/the-valley.git","change":"kqxmrvtzkqxmrvtzkqxmrvtzkqxmrvtz","version":2,"head":"4ae651e56c34b79b324aca341508cf35c3aaae8e","check":"prose-format","runner":"nix","cost":"quick","result":"passed","satisfied":"cached","duration_ms":1234,"eval_ms":980}
```

`attest run --timings` appends one line per check to
`${XDG_STATE_HOME:-$HOME/.local/state}/valley/timings.jsonl`, whether the check passed or failed.
The line for a `nix` check is appended once it and every `nix` check before it have ended, and the
line for each `command` check when it finishes. It creates the file and its directory when they are
missing, readable by their owner alone. A log that others can read is made readable by its owner
alone before a line is added. Anything at the path that is not a regular file, such as a FIFO, is
refused. `valley approve` passes `--timings` whenever it runs checks. Without the flag, `attest run`
prints its `time` lines, writes no log, and does not ask the nix store whether an output is already
there.

- `time` (`string`): When the check started, in UTC, to the millisecond. Every `nix` check starts
  when the shared evaluation starts.
- `repository` (`string`): The repository's `origin` remote, reduced to what names it. A URL keeps
  its scheme, host and path, and loses any user name, password, query and fragment. The scp-like
  form `user@host:path` keeps `host:path`. A local path is kept as it is. An `origin` in any other
  form is withheld. In its place, and when there is no `origin`, the field is the directory of the
  main working tree.
- `change` (`string`) and `version` (`integer`): The change ID and the version being approved.
  Omitted for a branch no record is on.
- `head` (`string`): The commit the check ran over.
- `check` (`string`) and `runner` (`string`): The check's name, and its runner, `nix` or `command`.
- `cost` (`string`): The cost class the policy declares for the check, `quick` or `slow`.
- `result` (`string`): `passed`, `failed`, or `error` when the check could not run at all, such as a
  flake check that does not evaluate.
- `satisfied` (`string`): `ran` when the command ran or nix built or fetched the output, `cached`
  when the output was already in the local nix store so nix built nothing, and `unknown` when the
  store could not be asked or did not answer within five seconds. `attest run` runs every check it
  is given, so it never reuses evidence that already exists.
- `duration_ms` (`integer`): The check's wall time in milliseconds. For a `command` check, it is the
  time the command ran. For a `nix` check, it is the check's evaluation (`eval_ms`), the store
  probe, and the time its own build ran. A `nix` check that does not evaluate ends at its evaluation
  error.
  - Per-check durations are not additive wall time. They can count shared evaluation repeatedly, and
    build durations can overlap when multiple slots are available.
- `eval_ms` (`integer`): How long evaluating a `nix` check took, in milliseconds. It counts the
  shared evaluation of all the `nix` checks, plus the time spent on this check alone, such as
  digesting its inputs or evaluating it on its own. Omitted for a `command` check.

A log that cannot be written produces one warning on standard error, and the run continues. Each
`time` line, warning and log line has one second to be written. One that fails or takes longer is
dropped, and the run continues without it.

### The telemetry spool

The telemetry spool holds a workstation's own records until the host has them (`implemented`).
Publishing is off until a checkout or the global configuration turns it on:

```sh
git config --global valley.telemetry true
git config valley.telemetry.remote origin   # optional; origin is the default
```

With `valley.telemetry` true, every public `valley` verb records one `command` record (its own run)
on exit. It carries the project, the CLI's version stamp, `verb`, `subverb` (a `knot` verb or
`telemetry` operation), `flags` (each known flag name once, never values or anything after `--`),
`status` (exit status), and `elapsed_ms` (wall time from the start of `valley`), and never an
argument's value, path, title, or body. It adds each phase's `<phase>_ms` (wall time, excluding
nested phases) and `<phase>_procs` (processes started). The phases are `fetch` (`ls-remote` and
`fetch`, `pending`'s and `rebase`'s fetch of origin included), `records` (reading change and outcome
records), `transfers` (verifying transfer statements), `knots`, `changes` (the queue's change
states), `checks` (the queue's check evidence), `conflicts` (merges comparing ready changes),
`policy` (policy at main), `main` (main's follow checks), `telemetry` (waiting for the worker's
telemetry read for main's lines, started by `pending` before reading origin), `branches` (pending's
branches and stacks), `steps` (the reviews a walk runs), and `other`. With telemetry off, `valley`
starts no extra process and writes no file: it reads the git configuration files directly and runs
`git` only when one mentions telemetry or includes another file. With telemetry on, the command runs
one `git config` and starts the background flusher. `review` of one change records no phases: its
time is the operator's reading. A walk records each step's review the same way, as a `review` of one
change from the step's repository, so a step read through a cache clone is its project's. `help`, a
verb's `--help`, `--version`, the internal verbs and the background flusher record nothing, and nor
does a `tail` that has become `nats sub`.

Every approval attempt also records its steps: `valley approve`, and each `[a]pprove` answer in
`valley review`, a stack's layers included. An attempt records its start, the policy it derived,
which checks origin's evidence covers and who signed that evidence, the checks it runs, the request
push and its end: `filed`, `refused`, or `interrupted` when the session exits during it. Each
attempt is a run of its own, so a review that is refused and approved again records two runs. Each
record carries the CLI's version stamp and executable path, the project, change, version and head,
and `elapsed_ms`, this machine's wall clock since the attempt began. `attest run` records the
progress of the checks it runs into the same spool, and writes each check's output to a log there. A
run whose evidence is all reused records no checks, and its approval is observable all the same.
Reviewing a change without approving it records nothing.

Each run is bound to a destination when it begins: the SSH destination of the checkout's
`valley.telemetry.remote`, else `origin`, as the remote spells it, `ssh://[user@]host[:port]`. Its
records go into that destination's own spool, and only to that destination. Two spellings of one
host are two destinations, because an alias in SSH's configuration can stand for another host, port
or key. A run keeps its destination whatever the checkout's remote says later, and whichever
checkout or `--remote` a flush runs from. Each spool has its own acknowledgement, lock and log
offsets, so one host's acknowledgement never stands for another's. Repositories on one destination
share its spool, and each record names its project and run.

The spools are `${XDG_STATE_HOME:-$HOME/.local/state}/valley/telemetry/spools/<key>`, readable by
their owner alone, where `key` begins the SHA-256 of the destination, and each spool's `destination`
file names it. Each is a telemetry stream of at most 8 MiB that loses its oldest records first, and
keeps the logs of its newest 16 runs, 256 KiB of each check's output at most. At most 4 spools exist
at once. A run for a fifth destination takes the place of a spool that has sent everything and has
lain idle for an hour; with none, the run is not recorded, and approve says so and goes on. The
single spool of earlier CLIs, `.../valley/telemetry/spool`, names no destination: it is kept and
never sent, and `valley telemetry flush` says so until it is removed.

One flusher per session runs in the background, from the first approval attempt on. It sends every
spool to its own destination every 2 seconds, and once more after the session ends. Each send runs
the `report` operation over that destination's SSH route, and needs the `report` grant there.
Records the host acknowledged are not sent again, and a record sent twice is stored once. New check
output goes with them as `check.output` records of at most 1 KiB each, up to 256 KiB a send. A send
that fails, a host that is down, or a destination that does not answer costs nothing but the send:
approve neither waits for it nor changes its outcome. `valley telemetry flush` sends what is left in
every spool, and exits 1 when a destination did not take its records; `--remote` limits it to the
spool of the destination that remote names. Recording a step costs approve one short local write,
given at most half a second.

### NixOS host options

On a NixOS valley host, machine paths, service toggles, static keys, and static grants are
configured under `services.valley` (`deployment choice`;
[`nix/valley-host.nix`](../nix/valley-host.nix)).

```nix
services.valley = {
  enable = true;
  config = ./valley.cue;
  dataDir = "/srv/git";
  authorizedKeys = [
    { principal = "operator"; key = "ssh-ed25519 AAAA... operator"; }
  ];
};
```

| NixOS option (`services.valley.*`)                                                           | Default                                                    | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| :------------------------------------------------------------------------------------------- | :--------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `enable`                                                                                     | `false`                                                    | Enables the valley git host (`valleyhook shell`, `valley-init` service, and repository hooks).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `user`, `group`, `dataDir`                                                                   | `"git"`, `"git"`, `"/srv/git"`                             | System user and group owning the bare `<project>.git` repositories, and the directory holding `<project>.git`, `.valley-converged`, and the optional `.valley-hold` push-hold sentinel.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `config`                                                                                     | (required)                                                 | Path to the host's `valley.cue` declaration (`package valley`), validated against `schema/valley.cue` at build time.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `authorizedKeys`                                                                             | `[]` (must be non-empty when `enable = true`)              | Static SSH public keys written to `/etc/ssh/authorized_keys.d/<user>`: plain strings authenticate as anonymous pushers (`VALLEY_PRINCIPAL=""`), and `{ key, principal }` submodules authenticate as `<principal>`. No key may appear twice, and `users.users.<user>.openssh.authorizedKeys.keyFiles` must be empty.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `extraPreReceive`                                                                            | `{}`                                                       | Attribute set mapping project name to a Nix store-path script run by `valleyhook pre-receive --then` after the push policy accepts a push.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `grants.approve`, `grants.request`, `grants.restack`                                         | `[]`, `[]`, `[]`                                           | Static principal lists holding the `approve` (approval) and `restack` boundary grants in `valleyhook`. `grants.request` declares the `approve` grant under the name it is also accepted as: its holders are the principals named in either list, and a principal named in both holds the grant once.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `bus.enable`, `bus.listen`, `bus.storeDir`                                                   | `false`, `"127.0.0.1:4222"`, `"${dataDir}/.bus"`           | Optional local NATS JetStream server for `valley.git.<repo>.*` events.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `integrator.enable`, `integrator.user`                                                       | `false`, `"valley-integrator"`                             | Spawns `valley-integrator@<project>` for every git-enabled project in `valley.cue` that declares a `protection` block (requires at least one protected project; `integrator.user` must differ from `services.valley.user`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `integrator.signingKeyFile`, `integrator.signingName`                                        | `null` (required when enabled), `null`                     | Runtime path to the integrator's Ed25519 private key and optional signer name (when `null`, `integrator` defaults to `<hostname>/attestations`). The effective name is published at `refs/the-valley/signers`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `integrator.knownSignersFile`                                                                | `null`                                                     | Runtime path to the `known-signers` file of trusted verifier keys (used by both `valleyhook` and `valley-integrator`). Required when `integrator.enable = true` and `identity.enable = false`; must be `null` whenever `identity.enable = true`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `integrator.signerProjects`                                                                  | `{}`                                                       | Signer names mapped to the projects their evidence counts in, as in `{ "worker/attestations" = [ "app" ]; }`. Rendered into the controllers' `--signer-projects` and published. An empty list counts nowhere. When `worker.enable` is on, the module maps `worker.signerName` to `worker.projects`, and a host's own entry for that name replaces the module's. Names and projects are printable ASCII with no space; the integrator's own name is refused.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `integrator.instanceProject`, `integrator.instancePolicy`                                    | `null`, `null`                                             | Exactly one must be set when `integrator.enable = true`: `instanceProject` names the hosted repository carrying `policy/instance/` (whose `refs/heads/main` must be protected) and causes `valley-init` to write `refs/the-valley/projects` and `valley-signers` to write `refs/the-valley/signers` there; `instancePolicy` names a local directory of floor `*.cue` files.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `integrator.interval`                                                                        | `"15s"`                                                    | The recovery interval of `integrator watch`: how long a controller waits after a pass when no mark or landing starts one sooner.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `identity.enable`, `identity.ref`, `identity.directory`, `identity.interval`                 | `false`, `"refs/heads/main"`, `"identity"`, `"5m"`         | Compiles `<directory>/*.cue` from `integrator.instanceProject` at `<ref>` (which must be covered by `protection`) into `/var/lib/valley-identity/{known-signers,authorized_keys.<user>,grants,approval-signers,approval-signers-hardware}` (`knownSignersFile` must be `null`). A compilation starts when `<ref>` moves, at 00:00 UTC, at boot, whenever `valley-init` succeeds, and when a controller starts; a start fails while `valley-init` has failed, until `valley-init` is started again. `<ref>` must be a direct ref in a repository using git's files ref storage, or its moves start nothing. `interval` is the recovery timer: it starts a compilation about that long after the last start, within systemd's default timer accuracy of a minute, for what the path unit misses.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `buildSlice.enable`, `buildSlice.cpuQuota`, `buildSlice.memoryMax`                           | `false`, `"400%"`, `"8G"`                                  | Places `nix-daemon.service` in `valley-builds.slice` with `CPUQuota`, `MemoryMax`, and `MemorySwapMax=0`, capping the total CPU and memory of all Nix daemon builds across all users on the host. When the slice hits `MemoryMax`, the kernel OOM killer kills whichever process in the slice uses the most memory, even if another build pushed the slice over the cap. Required when `worker.enable = true` (see [The build slice](architecture.md#the-build-slice)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `worker.enable`, `worker.projects`, `worker.signerName`                                      | `false`, every integrated project, (required when enabled) | Runs `valley-worker` on a timer over `projects` as the `valley-worker` user, signing attestations as `signerName`. `projects` defaults to every Git-enabled project in the host declaration that has a protection block, including the instance project. Requires `buildSlice.enable = true`, `integrator.enable = true`, `integrator.instanceProject != null`, non-empty `projects` served by this host, `signerName` different from the integrator's signing name, and `integrator.signerProjects.<signerName>` naming the same set of projects as `worker.projects`; order and duplicate entries do not affect the comparison. The module defaults that entry to `projects`; a host that sets it itself must name the same projects. Runs in `valley-builds.slice`, with the build capacity the three options below set. Connects to the host's repositories over `localhost` SSH as `user` (`git` by default); its generated key must be enrolled before it can fetch or push (see [The worker on the host](architecture.md#the-worker-on-the-host)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `worker.buildSlots`, `worker.maxJobs`, `worker.cores`                                        | `1`, `1`, `4`                                              | The most concurrent `nix build` processes for distinct check derivations in one batch (passed as `valley-worker --slots`; checks with the same derivation share one process). Each worker `nix build` may run up to `maxJobs` local derivation jobs, including dependencies (`max-jobs` in the worker's `NIX_CONFIG`), so the build phase allows up to `buildSlots × maxJobs` such jobs, with other clients' jobs additional. `cores` is the hint each derivation's builder gets as `NIX_BUILD_CORES`. The defaults allow one check build process at a time, with one local derivation job at a time and `NIX_BUILD_CORES=4`. `buildSlice.cpuQuota` and `buildSlice.memoryMax` are aggregate CPU-time and memory limits for the worker, its child processes, and the Nix daemon with its local builds for all users; the worker has no reserved share, and builds outside the slice are not covered. If memory cannot be reclaimed below `memoryMax`, the kernel kills a process in the slice, which may be an unrelated build, a daemon process, or the worker. If `attest` returns a failure and the worker survives to save it, later passes back off that batch.                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `worker.batches`                                                                             | `2`                                                        | The most batches a pass runs at once (passed as `valley-worker --batches`). A batch is one `attest run` for one ready change's missing checks. While a long batch runs, the pass starts another ready change's batch in a free slot. At worst the worker runs `batches × buildSlots` `nix build` processes, each building up to `maxJobs` derivations: `batches × buildSlots × maxJobs` local derivation builds, besides the evaluations, all inside `buildSlice.memoryMax`. Batches overlap their builds, and their evaluations run together only while their estimates fit the evaluation budget (`worker.evalMemoryShare`), so more batches overlap more builds but no more evaluation memory (`implemented`, `status/evalbudget.go`). Measure the slice's peak memory under a real load before raising it: `systemctl status valley-builds.slice` shows its memory now and its peak. A stop of `valley-worker.service` stops the pass and every `attest` it started.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `worker.evalMemoryShare`, `worker.evalMemoryBudget`                                          | `0.6`, `null`                                              | The evaluation budget: the memory the evaluations of the worker's batches may hold together (passed as `valley-worker --eval-share` or, when `evalMemoryBudget` is set, `--eval-budget`). By default it is `evalMemoryShare` of the worker's memory limit, the smallest `memory.max` of its cgroup and its ancestors, which is `buildSlice.memoryMax`, and never more than the host's memory. When the worker cannot find that limit, it evaluates one batch at a time and says so in its journal; set `evalMemoryBudget` there. `evalMemoryBudget`, a size such as `"12G"`, overrides the share. A batch's evaluation starts when its estimate fits the budget beside the evaluations already running, and otherwise waits (`implemented`, `status/evalbudget.go`). The default share, 0.6, leaves the other 0.4 of the slice to the builds of batches past their evaluations, to the nix daemon and to the worker: evaluations are bounded by the budget, but builds are not. To size them, read each project's evaluation peaks, `eval_max_rss_bytes` on `eval.end` (see [Telemetry answers](#telemetry-answers-valley-telemetryv1)). The budget should hold the largest peak: an evaluation estimated at more than the whole budget runs alone, and the worker reports it in its journal and as a `capacity` record. To let `batches` evaluations run at once, the budget should hold that many typical peaks. Raise the share when the builds are small, and lower it when builds need much memory. Raise `buildSlice.memoryMax`, where the host has the memory, to raise both.   |
| `restacker.enable`, `restacker.projects`, `restacker.sshKeyFile`                             | `false`, every integrated project, `null`                  | Runs `valley-restacker run` as `valley-restacker@<project>.service` for each of `projects` (setting `projects` selects exactly the projects listed), under the `valley-restacker` user and group it creates, with state in `/var/lib/valley-restacker/<project>` (mode `0700`). `projects` defaults to every Git-enabled project in the host declaration that has a protection block, including the instance project. Requires a non-empty `projects` of projects this host serves, `sshKeyFile`, `services.openssh.enable`, and exactly one of `integrator.instanceProject` or `integrator.instancePolicy` for the instance floor. `sshKeyFile` is the private key passed via systemd `LoadCredential` to authenticate to the host's sshd as `restacker.principal`. Enrolling the public key in `authorizedKeys` and granting the principal `restack` are **deployment choices** (see [The restacker on the host](architecture.md#the-restacker-on-the-host)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `restacker.principal`, `restacker.interval`                                                  | `"valley-restacker"`, `"15s"`                              | Principal name that `valley-restacker` pushes as and records as the uploader of each version it adds, and its `--interval` between passes.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `worker.keepOutputs`                                                                         | `7`                                                        | How many days the worker keeps each check output after the last batch that used it (passed as `valley-worker --keep-outputs`, in hours). The worker roots every output it builds or reuses in `roots/` in its state directory, so the host's garbage collection keeps it and a later change whose check has the same derivation finds it built. Each pass removes the roots no batch has used for longer than this. `null` roots nothing.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `worker.interval`, `worker.stateDir`                                                         | `"1m"`, `"/var/lib/valley-worker"`                         | Delay (`OnUnitInactiveSec`) between the end of one `valley-worker.service` pass and the start of the next, and how often a pass whose batches still run reads its projects again (passed as `valley-worker --interval`). A host switch never starts, restarts or stops the service, so it does not wait for a running pass, and that pass ends on the binary and configuration it started with; the next pass, from the timer or a wake, uses the new ones. The `0700` state directory (`stateDir`) is owned by `valley-worker`. Holds the worker's Ed25519 private key (`key`, mode `0400`, generated on first start), its public key (`key.pub`) and `known-signers` line (`verifier`), its `known_hosts`, the scratch repository (`origin/`), cached project clones (`cache/`), `lock` and `failures.json`, the evaluation reservations (`evaluations/`) and the record of evaluation peaks (`evaluations.json`), and `roots/`, the garbage-collector roots of the check outputs it keeps, and `main.json`, the `main` tips on which a pass found no follow run to start.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `telemetry.enable`, `telemetry.observers`, `telemetry.reporters`                             | `false`, `[]`, `[]`                                        | Serves the telemetry command through the git user's shell, with a collector per connection to `/run/valley-telemetry.sock`. `observers` hold the `observe` grant, which reads every source; `reporters` hold the `report` grant, which sends records ([`valley telemetry`](#valley-telemetry)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `telemetry.remoteSources`                                                                    | `[]`                                                       | Components on other machines, each `{ name, description, principal, staleAfter ? 3600 }`, catalogued as remote sources whose records are what `principal`, a reporter, sends.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `telemetry.localSources`                                                                     | `[]`                                                       | Units of the host's own, each source `{ name, description, units }`, such as `{ name = "converge"; description = "the service that converges this host"; units = [ "converge.service" ]; }`. Each is catalogued as an enabled local source and read as the module's own are: state, lifecycle, and with `--logs` journal output. Names must differ from every other source's and must not start with `report.`; evaluation fails otherwise. The collector reads only the listed units.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `onMain`                                                                                     | `{}`                                                       | Services of the host's own, each started when a project's `main` moves: `{ <name> = { project; unit; }; }`, such as `{ deploy = { project = "app"; unit = "converge.service"; }; }`. `project` is a project the host serves, and `unit` a service the host declares, named whole with `.service` in letters, digits, `_`, `.`, `:` and hyphens after the first character; a template's instance, and a service that sets `Restart=`, are refused. Each binding runs `valley-on-main-<name>.service` as the user `valley-on-main-<name>`, which holds no grant and writes the commit to run and a request in `/run/valley-on-main-<name>/`, and `valley-on-main-<name>.path`, which starts the service while a request exists; `<name>` is a lower-case letter, then up to 15 lower-case letters, digits or hyphens. The service is started for each new tip with `VALLEY_REPOSITORY` and `VALLEY_COMMIT` in its environment, which a first `ExecStartPre=` the module adds writes as root, read after any `EnvironmentFile=` the host names. Its start limit is the host's, and a start that limit refuses stops the path unit until the operator resets the service and restarts the path unit. Make it a oneshot without `RemainAfterExit` that tolerates running again for the same commit, and restart the bridge after replacing the repository; telemetry reads the three units as the source `on-main` ([A host's own unit when main moves](architecture.md#a-hosts-own-unit-when-main-moves)). Evaluation refuses a project the host does not serve and a service bound twice. |
| `backup.repositoryFile`, `backup.passwordFile`, `backup.sshKeyFile`, `backup.knownHostsFile` | `null`                                                     | Runtime secret paths required whenever `valley.cue` enables `backup` (`backup.enable` defaults to `true` when `backup` is declared).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |

#### The web publisher's options

The web publisher's module, `nixosModules.web-publisher`
([`nix/web-publisher.nix`](../nix/web-publisher.nix)), adds `services.valley.webPublisher` to a host
that imports the host module (`deployment choice`).

```nix
imports = [ the-valley.nixosModules.default the-valley.nixosModules.web-publisher ];
services.valley.webPublisher = {
  enable = true;
  destination = "example.org";
  receiver = "https://example.org";
  receiverTokenFile = "/run/keys/valley-web-receiver-token";
  principals = { operator = "operator"; alice = "agent"; };
};
```

| NixOS option (`services.valley.webPublisher.*`) | Default                         | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| :---------------------------------------------- | :------------------------------ | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `enable`                                        | `false`                         | Runs `valley-web-publish` on a timer. Needs `services.valley.integrator.instanceProject`, the instance repository the publisher reads.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `destination`                                   | (required)                      | The receiver's name, which every manifest is signed for.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `receiver`                                      | (required)                      | The receiver's base URL, `http://` or `https://`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `receiverTokenFile`                             | (required)                      | Runtime path (outside the Nix store) to the file holding the receiver's bearer token. Loaded as systemd credential `receiver-token` and passed as `--receiver-token`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `principals`                                    | `{}`                            | The display mapping, written to a JSON file for `--principals`. A principal it does not name is shown as `contributor`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `stateDir`                                      | `"/var/lib/valley-web-publish"` | The state directory, under `/var/lib`. The cache is the directory of the same name under `/var/cache`, given to the service as `XDG_CACHE_HOME`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `memoryMax`                                     | `"1G"`                          | The most memory a pass may use, with every program it runs (`MemoryMax`, with `MemorySwapMax=0`). Past it, the kernel ends the pass.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `maxBundles`                                    | `"1G"`                          | Passed as `--max-bundles`: the most the bundles of one export may hold together.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `maxStorage`                                    | `"16G"`                         | Passed as `--max-storage`: the most the state and cache directories may hold.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `allowedAddresses`                              | (required)                      | IPv4 or IPv6 addresses and prefixes that a pass may connect to (`IPAddressAllow`); the unit blocks all other addresses (`IPAddressDeny=any`). Set this to the receiver's addresses. The filter matches destination IP addresses only and permits any port on a listed address. Because the unit sets `GODEBUG=netdns=cgo`, the C library resolves host names through `nscd` outside the unit; include the DNS resolver's address only when `nscd` is disabled. Before each pass, `valley-web-publish-egress-check` sends a UDP datagram to `198.51.100.1` port `9` and starts the pass only if the filter rejects it with `EPERM`. An empty list or an entry covering `198.51.100.1` fails a module assertion. |

The module also passes `services.valley.identity.ref` as `--registry-ref` and
`services.valley.identity.directory` as `--registry-dir`, so the publisher reads the registry from
the same directory and ref in the instance repository as the identity compiler. It passes the host
module's JSON export of `services.valley.config` as `--host`, so the publisher reads the groups and
project placements the host declares. When the publisher is enabled, the host module requires the
instance repository's `protection` to cover that ref, just as it does when the identity compiler is
enabled (`implemented`, `nix/valley-host.nix`).

- **The pass:** `valley-web-publish.service` is a oneshot. It runs
  `valley-web-publish --instance-repo <dataDir>/<instanceProject>.git --instance <networking.hostName>`
  with the destination, receiver, token, display mapping, state directory, and size bounds above.
  The token reaches the unit via systemd `LoadCredential`, so the token file on disk can remain
  readable only by root. A token file path in the Nix store fails a module assertion. No switch
  starts the service: nothing wants it, and a changed unit is not restarted
  (`restartIfChanged = false`). A pass that runs longer than an hour is stopped (`TimeoutStartSec`).
- **The timer:** `valley-web-publish.timer` starts the first pass five minutes after the timer
  starts (`OnActiveSec`). After that it starts a pass five minutes after the last one ended
  (`OnUnitInactiveSec`). Both are delays only. When the switch that starts the timer runs longer
  than five minutes, the first pass can start inside it, and a later pass can start inside any later
  switch.
- **The sandbox:** The service runs as a dynamic user (`DynamicUser`) with the git group
  (`SupplementaryGroups`), so it can read the repositories and owns nothing on disk but its state
  and cache. Its environment carries `safe.directory` entries as `GIT_CONFIG_COUNT`,
  `GIT_CONFIG_KEY_<n>`, and `GIT_CONFIG_VALUE_<n>`. git reads them after the system and global
  configuration, and adds them to what those set. So the first entry is empty, which resets the
  list, and one exact entry follows for each repository the host declaration serves, with no
  wildcard. A system configuration with `safe.directory=*` then trusts no other repository for the
  service. `ProtectSystem=strict` leaves the filesystem read-only except the state and cache
  directories, and the repositories are listed in `ReadOnlyPaths`. `InaccessiblePaths` holds the git
  user's `<dataDir>/.ssh`, `/var/lib/valley-integrator`, the integrator's signing key file, the
  worker's state directory when the worker runs, and the backup's secret files. `web-publisher-e2e`
  runs the unit in a NixOS machine with a probe in place of the publisher under a system
  configuration with `safe.directory=*`. The probe reads a served repository and the token
  credential, and cannot read an undeclared repository, write to a repository, or read the git
  user's ssh key, the backup key, or the token's source file.

#### The web receiver's options

The web receiver module, `nixosModules.web-receiver`
([`nix/web-receiver.nix`](../nix/web-receiver.nix)), adds `services.valley.webReceiver` to an edge
host (`deployment choice`). It stands alone and requires no other module of the-valley.

```nix
imports = [ the-valley.nixosModules.web-receiver ];
services.valley.webReceiver = {
  enable = true;
  instance = "valley-host";
  destination = "example.org";
  verifiers = [ "valley-host/web-export+1a2b3c4d+AQ..." ];
  tokenFile = "/run/keys/valley-web-receiver-token";
  listen = "192.0.2.10:8081";
  webListen = "127.0.0.1:8080";
};
```

| NixOS option (`services.valley.webReceiver.*`) | Default                 | Meaning                                                                                                                                        |
| :--------------------------------------------- | :---------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------- |
| `enable`                                       | `false`                 | Runs `valley-web-receive` and `valley-web` over a shared state directory.                                                                      |
| `instance`                                     | (required)              | Instance name required in every manifest (matches the publishing host's `networking.hostName`).                                                |
| `destination`                                  | (required)              | Destination name required in every manifest (matches the publisher's `destination`).                                                           |
| `verifiers`                                    | (required)              | Non-empty list of publisher verifier lines, written to a Nix store file for `--verifiers`. An empty list fails a module assertion.             |
| `tokenFile`                                    | (required)              | Runtime path (outside the Nix store) to the bearer token file. Loaded by the receiver unit as credential `token` and passed as `--token-file`. |
| `listen`                                       | (required)              | TCP listen address for `valley-web-receive`, reached by the publisher.                                                                         |
| `webListen`                                    | (required)              | TCP listen address for `valley-web`, reached by readers or a reverse proxy.                                                                    |
| `origin`                                       | `null`                  | Public HTTPS origin passed to `valley-web` as `--origin`. When set, readers sign in with read links, and the module provisions `browser/`.     |
| `stateDir`                                     | `"/var/lib/valley-web"` | Shared state directory under `/var/lib`. Both units take its descriptor, `<stateDir>/store`, as `--state`.                                     |
| `maxBody`, `maxUpload`, `maxStorage`           | `"1G"`, `"2G"`, `"8G"`  | Size limits passed to `valley-web-receive` as `--max-body`, `--max-upload`, and `--max-storage`.                                               |
| `receiverMemoryMax`, `webMemoryMax`            | `"2G"`, `"1G"`          | Per-unit `MemoryMax` (with `MemorySwapMax=0`) for `valley-web-receive.service` and `valley-web.service`.                                       |

- **The units:** `valley-web-receive.service` runs as system user `valley-web-receive` and
  `valley-web.service` runs as system user `valley-web`, both in group `valley-web`. Both units
  start at boot (`wantedBy = multi-user.target`) and restart on failure (`Restart=on-failure`).
  `valley-web.service` starts after `valley-web-receive.service`, and neither unit requires the
  other.
- **The state directory:** `valley-web-receive.service` owns the state directory (`StateDirectory`)
  with mode `0750` and group `valley-web`, so `valley-web` reads it through the group.
  `valley-web.service` lists the state directory in `ReadOnlyPaths`.
- **The browser state:** When `origin` is set, systemd-tmpfiles creates the state directory as
  `valley-web-receive:valley-web` with mode `0750` and `<stateDir>/browser` as
  `valley-web:valley-web` with mode `0700` before either unit starts. `valley-web.service` lists
  `<stateDir>/browser` in `ReadWritePaths`, and `valley-web-receive.service` lists it in
  `InaccessiblePaths`. `valley-web.service` also sets `LimitCORE=0` to disable core dumps.
- **The sandbox:** Both units run with `ProtectSystem=strict`, `PrivateTmp`, `PrivateDevices`,
  `NoNewPrivileges`, no capabilities, `@system-service` system calls, and `UMask=0077`. Each unit
  can write to its private `/tmp` and `/var/tmp` (created by `PrivateTmp` and removed by systemd
  when the unit stops) and to the host's `/dev/shm` (kept writable by `PrivateDevices`). Aside from
  those temporary paths, `valley-web.service` can write only to `<stateDir>/browser` when `origin`
  is set, and nowhere when `origin` is unset. `valley-web-receive.service` can write only to the
  state directory outside `browser/`.

`module-eval` checks the rendered unit settings, users, modes, credentials, ordering, and limits
without running the units.

---

## Project storage ref layout and bounds

Every repository on a valley host separates **the source** (`refs/heads/main` and `refs/tags/*`),
topic branches (`refs/heads/<branch>`), and **project storage** (`refs/the-valley/*`), and
`valleyhook pre-receive` validates every SSH push against fixed structural rules and size limits
([`valleyhook/policy.go`](../valleyhook/policy.go)).

### Push-wide bounds

`valleyhook` enforces five repository-wide and push-wide counters before accepting a push:

```sh
git push --atomic origin topic refs/the-valley/changes/main/nxvpwlkmqtsrzyoukklnpmqrstuvwxyz
```

| Bound                                                | Value                                                          | Enforcement                                                                                                                                                                                                                                                                                                                                                                                          |
| :--------------------------------------------------- | :------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Ref updates per push (`maxUpdates`)                  | `<= 1,000`                                                     | Refuses the entire push before evaluating any ref.                                                                                                                                                                                                                                                                                                                                                   |
| Change record updates per push (`MaxRecordUpdates`)  | `<= 32`                                                        | Refuses the push if more than 32 `refs/the-valley/changes/*` refs are updated in one push.                                                                                                                                                                                                                                                                                                           |
| Change records per repository (`MaxRecords`)         | `<= 2,000` (soft push cap)<br>`<= 4,000` (hard integrator cap) | `valleyhook` refuses creating a new change record when `existingRecords + recordCreates > 2,000` (concurrent pushes can briefly exceed it). The integrator refuses to reconcile any pass if a repository holds more than `4,000` change records (`recordLimit = 4000`). A project that sets `retainChangeRecords` frees no room by deleting records, so it reaches the soft cap after 2,000 changes. |
| Restack report updates per push (`MaxReportUpdates`) | `<= 64`                                                        | Refuses the push if more than 64 `refs/the-valley/restack/*` refs are updated in one push.                                                                                                                                                                                                                                                                                                           |
| Check requests per principal (`maxCheckRequests`)    | `<= 32` (soft push cap)                                        | `valleyhook` refuses creating a check request when the requests the pushing principal holds in the repository and the ones the push creates under its name together exceed 32 (concurrent pushes can briefly exceed it). Moves and deletes create none.                                                                                                                                              |

### Ref layout, permissions, and object bounds

The table below lists every ref namespace on a valley host, who may write it over SSH vs. locally on
the host, the required git object type, and the size bounds enforced by `valleyhook`. After checking
a ref's namespace rule below, `valleyhook` also checks `#Protection.refs` (`deployment choice`): if
any protected pattern matches a ref in **any** namespace (`refs/heads/*`, `refs/tags/*`, or
`refs/the-valley/*`), the pushing principal must also be listed in `#Protection.writers`.

| Ref pattern                                                                                               | Purpose                                                                                                                        | Who may write                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Object type and layout                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Size and structure bounds                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| :-------------------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `refs/heads/main` (or any ref matching `#Protection.refs`)                                                | Protected integration branch (`the source`)                                                                                    | **Local host write:** `valley-integrator` via `git update-ref` (`implemented`).<br>**SSH push:** Only principals listed in `#Protection.writers` (`deployment choice`, default `[]` when `protection` is declared; if `protection` is omitted in `valley.cue`, all branches are open).                                                                                                                                                                                                                                                                                                                                                                                                                                                               | Commit object                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Standard git commit; `refs/heads/main` is replicated to `mirrors` by `valley-publish`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `refs/heads/<branch>` (unprotected)                                                                       | Topic branches                                                                                                                 | Any SSH key in `authorized_keys` (named principal or anonymous pusher).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Commit object                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | `<branch>` must pass `git check-ref-format`; not replicated to `mirrors`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `refs/tags/<tag>` (and any ref outside `refs/heads/`, `refs/replace/`, `refs/notes/`, `refs/the-valley/`) | Release tags (`the source`) and custom refs                                                                                    | Closed by default (`implemented`); opened over SSH only to principals listed in a matching `#Project.grants.<name>` (`#RefGrant`) in `valley.cue` (`deployment choice`), and also requires `#Protection.writers` if matched by `#Protection.refs`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Any git object (tag, commit, tree, or blob)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | `refs/tags/*` is replicated to `mirrors` by `valley-publish`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `refs/replace/*`, `refs/notes/*`                                                                          | Git object replacements and notes                                                                                              | **Nobody.** Categorically refused on all SSH pushes (`implemented`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Always refused.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Any symbolic ref                                                                                          | Symbolic ref target                                                                                                            | **Nobody.** Categorically refused on all SSH pushes (`implemented`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Always refused.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `refs/refs/*`, `refs/heads/refs/*`, `refs/tags/refs/*`, `refs/remotes/refs/*`                             | A ref named like another ref: when the ref it is named for is missing, git reads, fetches and pushes to it in that ref's place | **Nobody** creates or updates one, whatever a grant or a protection block says (`implemented`). A delete follows the rule of its namespace.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Report existing ones with the `git for-each-ref` invocation in [Find refs named like other refs](./guide.md#find-refs-named-like-other-refs).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `refs/the-valley/changes/main/<change-id>`                                                                | Change record (`valley-change-record/v1`)                                                                                      | **Create:** Any named principal (becomes `owner`).<br>**Add version / `unready` / `re-ready` / `withdraw`:** Change `owner` or an `approve` grant holder.<br>**Add restacked version (`ready` → `ready`, same `branch` & `title`):** `restack` grant holder.<br>**Delete:** `approve` grant holder only, and nobody in a project that sets `retainChangeRecords` (see [Host configuration](#host-configuration-schemavalleycue)).<br>(`valleyhook` accepts target `main` only; `<change-id>` is `[k-z]{32}`).                                                                                                                                                                                                                                        | **Commit** whose root **tree** contains a single regular file (`100644`) named `record.json`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Commit `<= 4 KiB` (`4,096` bytes);<br>Tree `<= 1 KiB` (`1,024` bytes, 1 entry `100644 record.json`);<br>Blob `record.json` `<= 64 KiB` (`65,536` bytes);<br>`<= 1,000` versions, `seq <= 100,000`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `refs/the-valley/restack/main/<change-id>`                                                                | Restack report (`valley-restack-report/v1`)                                                                                    | **Create / extend (`P = []` or `P = [old]`):** Principals holding the `restack` grant, only for a `<change-id>` that already has a change record on `main`.<br>**Delete or history rewrite:** Refused.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | **Commit** whose root **tree** contains a single regular file (`100644`) named `report.json`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Commit `<= 4 KiB` (`4,096` bytes);<br>Tree `<= 1 KiB` (`1,024` bytes, 1 entry `100644 report.json`);<br>Blob `report.json` `<= 64 KiB` (`65,536` bytes);<br>`<= 64` layers, `<= 100` conflict paths, `<= 64` blocking requests.                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `refs/the-valley/reviews/<target>/<change-id>`                                                            | Review history (`the-valley/review/v1`)                                                                                        | **SSH push:** Nobody (`implemented`): the hook has no rule for the namespace and refuses it. Admitting appends is `not built`; see [Review record](#review-record-the-valleyreviewv1).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | **Commit** whose root **tree** contains a single regular file (`100644`) named `review.json`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Commit `<= 4 KiB`;<br>Tree `<= 1 KiB`;<br>Blob `review.json` `<= 64 KiB`;<br>`<= 512` reviews per history.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `refs/the-valley/attestations/<tree-digest>/<key-hash>`                                                   | Signed check attestations and integrator transfer statements                                                                   | **Create over SSH:** Any pusher, provided `--known-signers` is configured and every note in the tree verifies under a known signer with key hash `<key-hash>` (`[0-9a-f]{8}`) for `<tree-digest>` (`[0-9a-f]{64}`).<br>**Update over SSH:** Adds notes. The new tree meets every rule of a create, keeps every note of the old tree at its path byte for byte, and holds at least one more.<br>**Delete over SSH:** Refused.<br>**Local host write:** `valley-integrator` writes countersigned `<check>/statement.note` and its transfer statement at `transfer.d/<2 hex>/<2 hex>/<rest>.note` under its own `<key-hash>`, in the landing's ref transaction. It keeps every other note the ref holds, and refuses to write a tree past these bounds. | **Tree** object (not a commit) containing `100644` note blobs (such as `<check>/statement.note` and `transfer.d/<2 hex>/<2 hex>/<rest>.note`).                                                                                                                                                                                                                                                                                                                                                                                                                                         | Tree depth `<= 4` (root tree is depth 1);<br>`<= 64` entries per tree object;<br>`<= 256` total entries visited across walk (`>= 1` note blob required);<br>Each tree object `<= 16 KiB` (`16,384` bytes);<br>Each note blob (`100644`) `<= 64 KiB` (`65,536` bytes);<br>Total bytes read in walk `<= 1 MiB` (`1,048,576` bytes).                                                                                                                                                                                                                                                                                                                                 |
| `refs/the-valley/integration-requests/<target>/<request>`                                                 | Integration request (approval of a commit)                                                                                     | **Create / replace / delete over SSH:** Principals holding the `approve` grant, also accepted as `request` (`valleyhook` checks the `refs/the-valley/integration-requests/` prefix and the `approve` grant).<br>**Local host delete:** `valley-integrator` deletes the ref (CAS on request head) when a change lands or when voiding a `withdrawn` change's request.                                                                                                                                                                                                                                                                                                                                                                                 | **Commit** object (written by `valley approve` and required by `valley-integrator` at `refs/the-valley/integration-requests/main/<request>`, where `<request>` contains no `/`).                                                                                                                                                                                                                                                                                                                                                                                                       | Must resolve to a commit object in the repository for the integrator to consider it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `refs/the-valley/approvals/main/c-<change-id>`                                                            | Approval: an approver's signed statement that one recorded head of the change may land                                         | **Create / replace / delete over SSH:** Principals holding the `approve` grant, also accepted as `request` (`implemented`). Owning the change and the `restack` grant confer nothing.<br>Nothing reads it to decide a landing (`not built`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | **Blob** holding one [approval note](#approval-statement-the-valleyapprovalv1) whose statement names `<change-id>` and `main`, and the head of the change's integration request beside it, the one the push writes or else the one stored, at a version the change's record gives that head, when the note is written; a note with no request beside it is not compared. A later request-only push, or two non-atomic pushes racing, can leave a note beside a request it does not name, and such a pair is not an approval. The hook checks the note's form, not whose key signed it. | Blob `<= 2 KiB` (`2,048` bytes), sized before it is read.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `refs/the-valley/check-requests/<principal>/<worktree>/<attempt>`                                         | Check request: a commit whose required `nix` checks the check worker builds, outside any change                                | **Create / replace / delete over SSH:** The named principal `<principal>` alone.<br>**Delete over SSH:** Also principals holding the `approve` grant.<br>Nothing reads it to decide a landing.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | **Commit** object. `<worktree>` and `<attempt>` are tokens the requesting client makes, 16 lowercase hexadecimal digits each.                                                                                                                                                                                                                                                                                                                                                                                                                                                          | At most 32 per principal in a repository (soft; see [Push-wide bounds](#push-wide-bounds)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `refs/the-valley/integration-outcomes/<target>/<request>`                                                 | Integrator outcome record                                                                                                      | **SSH push:** Nobody (`implemented`).<br>**Local host write:** `valley-integrator` writes after judging a request, and for a landing in the landing's ref transaction.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | **Blob** object (single line of space-separated fields).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | 4 or 5 whitespace-separated fields terminated by `\n`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `refs/the-valley/integration-landings/<target>/<head>`                                                    | Integrator landing record                                                                                                      | **SSH push:** Nobody (`implemented`).<br>**Local host write:** `valley-integrator` writes one per landed head, in the landing's ref transaction.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | **Commit** object with no parent, whose tree holds one blob, `landing`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Three lines, each `<key> <value>\n`: `landed`, `request`, `head`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `refs/the-valley/integration-inputs/<target>/<request>`                                                   | Integrator inputs record                                                                                                       | **SSH push:** Nobody (`implemented`).<br>**Local host write:** `valley-integrator` writes it with the outcome record of the same name, in one ref transaction, except for a landing or a voiding.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | **Blob** object (single line of two space-separated fields).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | `<inputs-digest> <outcome-blob-oid>\n` (see [Integrator inputs record](#integrator-inputs-record-refsthe-valleyintegration-inputstargetrequest)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `refs/the-valley/knots`                                                                                   | Project plan graph (exact ref name; `refs/the-valley/knots/*` is closed)                                                       | **Create (`P = []`) / update (`P = [old]`):** Any named principal (`Committer` must match pushing principal, commit message must end with `Valley-Op: <16-hex>`).<br>**Delete or non-fast-forward:** Refused.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | **Commit** whose **tree** holds `<type-dir>/<id>-<slug>.md` and `comments/<id>/<stamp>-<op>.md` (`100644` blobs).                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Commit `<= 16 KiB` (`16,384` bytes);<br>Changed paths per commit `<= 32`;<br>Tree depth `<= 3`, `<= 20,000` entries/tree, `<= 30,005` total walk entries, each tree `<= 2 MiB`;<br>Knot file `<= 64 KiB`, `<= 5,000` knots;<br>Comment file `<= 16 KiB`, `<= 20,000` comments;<br>Total walk read `<= 64 MiB`, hook deadline `5s`.                                                                                                                                                                                                                                                                                                                                |
| `refs/the-valley/flow/data`                                                                               | Agent-run client conversation storage (exact ref name; other refs under `refs/the-valley/flow/` are closed)                    | **SSH push:** Closed by default (`implemented`); opened only to principals listed in a matching `#Project.grants.<name>` (`#RefGrant`) in `valley.cue` (`deployment choice`), and also requires `#Protection.writers` if matched by `#Protection.refs`. Once granted, create, update (including non-fast-forward), and delete are allowed; pushes to a symbolic ref or lookalike ref name are refused. Granting it confers no other power (not `approve`, not `restack`, not protected refs, and no other ref under `refs/the-valley/`).                                                                                                                                                                                                             | Any git object                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Not replicated to `mirrors`, not exported to the web edge, and not read by the integrator or check worker.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `refs/the-valley/projects`                                                                                | Hosted project list in the instance repository                                                                                 | **SSH push:** Nobody (`implemented`).<br>**Local host write:** `valley-init` writes in `integrator.instanceProject`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | **Blob** object                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Sorted enabled git project names, one per line, terminated by `\n`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `refs/the-valley/signers`                                                                                 | What clients verify transfer statements with, in the instance repository                                                       | **SSH push:** Nobody (`implemented`).<br>**Local host write:** `valley-signers` (`integrator publish-signers`) writes in `integrator.instanceProject`, under a lock and with a compare-and-swap. The integrator, in the `git` group that can write the repository, can also write it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                | **Tree** object                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | `100644` blobs: `integrator-name`, the signing name followed by `\n`; `known-signers`, the controllers' known-signers file, byte for byte; `approval-signers` and `approval-signers-hardware`, the [approval signers files](#approval-signers-files) `identity compile` writes, byte for byte after their [authority stamp](#authority-stamp) line, and empty when `identity.enable` is off; `instance-id`, the [instance identity](#approval-statement-the-valleyapprovalv1) followed by `\n`, once the instance repository has a `refs/heads/main`; and, when `integrator.signerProjects` is set, `signer-projects`, their signer projects file, byte for byte. |
| Any other `refs/the-valley/*`                                                                             | Reserved for host machinery                                                                                                    | **SSH push:** Nobody (`implemented`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | —                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Always refused on push.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |

---

## Wire formats and JSON schemas

This section specifies the exact wire formats for records in project storage and the JSON documents
emitted by `--json` commands.

### Change record (`valley-change-record/v1`)

A change record tracks a change's owner, target branch, state (`ready`, `draft`, or `withdrawn`),
version history, and active version as `record.json` inside a commit at
`refs/the-valley/changes/main/<change-id>` ([`change/record.go`](../change/record.go),
[`valleyhook/record.go`](../valleyhook/record.go)).

```json
{
  "schema": "valley-change-record/v1",
  "change_id": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "target": "main",
  "owner": "operator",
  "state": "ready",
  "seq": 2,
  "versions": [
    {
      "n": 1,
      "head": "git-sha1:1111111111111111111111111111111111111111",
      "title": "Add greeting helper",
      "branch": "greeting",
      "uploader": "operator"
    },
    {
      "n": 2,
      "head": "git-sha1:2222222222222222222222222222222222222222",
      "title": "Add greeting helper",
      "branch": "greeting",
      "uploader": "operator"
    }
  ],
  "active": 2
}
```

- **Strict JSON rules:** Valid UTF-8, no duplicate keys in any object, no unknown fields, no
  trailing tokens after the root object, and plain digit integers only (`3.0` and `3e0` are
  rejected).
- **Top-level fields:**
  - `schema` (`string`): Must be `"valley-change-record/v1"`.
  - `change_id` (`string`): 32 lowercase letters in `k`–`z` (`[k-z]{32}`), matching `<change-id>` in
    the ref name.
  - `target` (`string`): Valid UTF-8 branch name matching `<target>` in the ref name (`valleyhook`
    admits `"main"` only).
  - `owner` (`string`): Principal name (`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`). Set to the pushing
    principal on creation and never changes on update.
  - `state` (`string`): `"ready"`, `"draft"`, or `"withdrawn"`.
  - `seq` (`int`): Monotonically increasing update counter in `1..100000` (`MaxSeq = 100000`).
    Starts at `1` on creation and increases by exactly `1` on every update.
  - `versions` (`array` of objects): `1..1000` entries (`MaxVersions = 1000`), numbered
    `n: 1, 2, ...` in order with no gaps. Prior versions are immutable once recorded.
  - `active` (`int`): 1-based version number in `1..len(versions)`. Every `valleyhook` transition
    sets `active` to `1` on create, keeps `active` unchanged on state changes, and sets `active` to
    `len(versions)` on a new version, so `active` on a host-validated record always equals
    `len(versions)`.
- **`versions[]` fields:**
  - `n` (`int`): `i + 1` (1-based index).
  - `head` (`string`): `"git-sha1:<40-lowercase-hex>"` naming a commit object in the repository.
  - `title` (`string`): `1..200` bytes (`MaxTitle = 200`) of valid UTF-8 with no Unicode control
    characters.
  - `branch` (`string`): `""` (empty) or a valid UTF-8 git branch name (`ValidBranch`).
  - `uploader` (`string`): Principal name of the pusher that added this version.
- **Record commit parent-history and transition table:**

| Transition      | Authorized principal                                                    | Record commit parents `P`                                                                      | State and field rules                                                                                                                                                                                                                                                          |
| :-------------- | :---------------------------------------------------------------------- | :--------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Create**      | Any named principal (`p`)                                               | `P = [h]` (1 parent: version 1's `head` commit `h`)                                            | `seq = 1`, `active = 1`, `len(versions) = 1`, `versions[0].head = "git-sha1:" + h`, `owner = p`, `versions[0].uploader = p`, `state = "ready"`.                                                                                                                                |
| **New version** | `owner` or `approve` grant holder                                       | `P = [old, h]` (2 parents: replaced record commit `old`, then new version's `head` commit `h`) | Appends exactly 1 version (`n = len(before.versions) + 1`, `head = "git-sha1:" + h != before.activeVersion.head`, `uploader = p`), `active = n`, `seq = before.seq + 1`, `state = "ready"` (from `ready`, `draft`, or `withdrawn`).                                            |
| **Unready**     | `owner` or `approve` grant holder                                       | `P = [old]` (1 parent: replaced record commit `old`)                                           | `before.state = "ready"` → `after.state = "draft"`; `seq = before.seq + 1`; `owner`, `active`, and `versions` unchanged.                                                                                                                                                       |
| **Re-ready**    | `owner` or `approve` grant holder                                       | `P = [old]` (1 parent: replaced record commit `old`)                                           | `before.state` in `{"draft", "withdrawn"}` → `after.state = "ready"`; `seq = before.seq + 1`; `owner`, `active`, and `versions` unchanged. (`withdrawn` → `draft` is refused.)                                                                                                 |
| **Withdraw**    | `owner` or `approve` grant holder                                       | `P = [old]` (1 parent: replaced record commit `old`)                                           | `before.state` in `{"ready", "draft"}` → `after.state = "withdrawn"`; `seq = before.seq + 1`; `owner`, `active`, and `versions` unchanged.                                                                                                                                     |
| **Restack**     | `restack` grant holder (who is neither `owner` nor an `approve` holder) | `P = [old, h]` (2 parents: replaced record commit `old`, then new version's `head` commit `h`) | `before.state = "ready"` → `after.state = "ready"`; appends 1 version (`head = "git-sha1:" + h != before.activeVersion.head`, `uploader = p`) keeping `branch == before.activeVersion.branch` and `title == before.activeVersion.title`; `active = n`, `seq = before.seq + 1`. |
| **Delete**      | `approve` grant holder                                                  | Ref deletion (`new = 0000...`)                                                                 | Deletes `refs/the-valley/changes/main/<change-id>`.                                                                                                                                                                                                                            |

### Restack report (`valley-restack-report/v1`)

A restack report records what an automated restack attempt observed and published for a change as
`report.json` inside a commit at `refs/the-valley/restack/main/<change-id>`
([`change/report.go`](../change/report.go), [`valleyhook/report.go`](../valleyhook/report.go),
[`rebase/report.go`](../rebase/report.go)).

```json
{
  "schema": "valley-restack-report/v1",
  "change_id": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "target": "main",
  "target_tip": "git-sha1:3333333333333333333333333333333333333333",
  "operation": "20261017T203500Z-1",
  "result": "conflict",
  "layers": [
    {
      "change_id": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
      "record": "git-sha1:4444444444444444444444444444444444444444",
      "version": 2,
      "head": "git-sha1:2222222222222222222222222222222222222222",
      "branch": "greeting",
      "branch_tip": "git-sha1:2222222222222222222222222222222222222222",
      "published": null
    }
  ],
  "failing_layer": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "conflict_paths": ["greeting.txt"],
  "blocking_requests": [],
  "refusal": null
}
```

- **Parent history:** The first report commit at `refs/the-valley/restack/main/<change-id>` has `0`
  parents (`P = []`); every subsequent report commit has the replaced report commit as its single
  parent (`P = [old]`); deletions are refused.
- **Fields and cross-field invariants:**
  - `schema` (`string`): Must be `"valley-restack-report/v1"`.
  - `change_id` (`string`): `[k-z]{32}`, matching the ref's `<change-id>` and appearing in
    `layers[]`.
  - `target` (`string`): Valid UTF-8 branch name matching the ref's `<target>` (`"main"` in
    `valleyhook`).
  - `target_tip` (`string`): `"git-sha1:<40-hex>"`.
  - `operation` (`string`): `1..64` bytes (`MaxOperation = 64`) matching
    `^[a-zA-Z0-9][a-zA-Z0-9._:-]*$`.
  - `result` (`string`): One of `"conflict"`, `"blocked"`, `"partial"`, `"complete"`, or
    `"superseded"`.
  - `layers` (`array` of objects): `1..64` items (`MaxRestackLayers = 64`), unique by `change_id`,
    containing the report's `change_id`. Each item has:
    - `change_id` (`string`): `[k-z]{32}`.
    - `record` (`string`): `"git-sha1:<40-hex>"` (the change record commit observed).
    - `version` (`int`): `1..1000` (the active version number observed).
    - `head` (`string`): `"git-sha1:<40-hex>"` (that version's head).
    - `branch` (`string`): `""` or valid UTF-8 branch name.
    - `branch_tip` (`string` or `null`): `"git-sha1:<40-hex>"` or `null` (must be `null` when
      `branch == ""`).
    - `published` (`object` or `null`): Must be `null` when `branch == ""` or when `result` is
      `"conflict"` or `"blocked"`. When non-null, carries
      `{ "head": "git-sha1:<40-hex>", "version": <int 1..1000 or null>, "record": <"git-sha1:<40-hex>" or null> }`
      where `version` and `record` are either both non-null or both `null`. When
      `result == "complete"`, every layer must have a non-null `published` with non-null `version`
      and `record`.
  - `failing_layer` (`string` or `null`): `null` or a `change_id` present in `layers[]` (required to
    be non-null when `result == "conflict"`).
  - `conflict_paths` (`array` of `string`): `0..100` items (`MaxConflictPaths = 100`), each
    `1..1024` bytes (`MaxConflictPath = 1024`) of valid UTF-8 without control characters.
  - `blocking_requests` (`array` of objects): `0..64` items (`MaxBlockingRequest = 64`), unique by
    `ref`. Each item has `ref` (`refs/the-valley/integration-requests/<target>/<name>`, `<= 256`
    bytes, `MaxRequestRef = 256`) and `tip` (`"git-sha1:<40-hex>"`).
  - `refusal` (`string` or `null`): `null` or `1..2048` bytes (`MaxRefusal = 2048`) of valid UTF-8
    without control characters.
- **Currency rule (`Origin.Current`):** A report is marked `current: true` in CLI outputs only while
  `refs/heads/main` is still at `target_tip`, every `blocking_requests[]` ref is still at `tip`, and
  for every layer, `refs/the-valley/changes/main/<change_id>` is at `published.record` (if non-null,
  else `record`) and `refs/heads/<branch>` (when `branch != ""`) is at `published.head` (if
  `published` is non-null, else `branch_tip`, or still absent when `branch_tip == null`). Otherwise
  `current` is `false` (historical).

### Review record (`the-valley/review/v1`)

A review records one reviewer's judgment of one version of a change as `review.json` inside a commit
at `refs/the-valley/reviews/<target>/<change-id>` ([`review/review.go`](../review/review.go),
[`review/binding.go`](../review/binding.go), [`review/history.go`](../review/history.go)). The
module is `implemented`. Admitting a review over SSH is `not built`: the push hook refuses every
push to `refs/the-valley/reviews/`.

```json
{
  "schema": "the-valley/review/v1",
  "review_id": "0123456789abcdef0123456789abcdef",
  "change_id": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "target": "main",
  "review": "docs-style",
  "reviewer": "alice",
  "verdict": "request-changes",
  "withdraws": null,
  "binding": {
    "record": "git-sha1:4444444444444444444444444444444444444444",
    "version": 2,
    "head": "git-sha1:2222222222222222222222222222222222222222",
    "target_tip": "git-sha1:3333333333333333333333333333333333333333",
    "base": "git-sha1:1111111111111111111111111111111111111111",
    "delta": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
  },
  "summary": "Two sentences carry two new ideas each.",
  "notes": [
    {
      "side": "after",
      "path": "docs/guide.md",
      "blob": "git-sha1:5555555555555555555555555555555555555555",
      "lines": { "start": 12, "end": 14 },
      "body": "Split this sentence."
    }
  ],
  "provenance": {
    "harness": "agent-runner 0.9.1",
    "model": "claude-opus-5-5",
    "settings": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
    "inputs": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
    "input_tokens": 1200,
    "output_tokens": null
  }
}
```

- **Strict JSON rules:** The change record's: valid UTF-8, no duplicate keys in any object, no
  unknown fields (a key in another case is unknown), every field present with its exact type, no
  trailing tokens, and plain digit integers only. The whole file is `<= 64 KiB` (`MaxRecord`).
- **Fields:**
  - `schema` (`string`): Must be `"the-valley/review/v1"`.
  - `review_id` (`string`): 32 lowercase hex digits, unique within the history (`review.NewID`).
  - `change_id` (`string`): `[k-z]{32}`, matching the ref's `<change-id>`.
  - `target` (`string`): Valid UTF-8 branch name matching the ref's `<target>`.
  - `review` (`string`): The review's name, `^[a-z][a-z0-9-]*$`, `1..64` bytes.
  - `reviewer` (`string`): Principal name (`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`).
  - `verdict` (`string`): `"approve"`, `"request-changes"`, or `"withdraw"`.
  - `withdraws` (`string` or `null`): The `review_id` a withdrawal takes back; `null` for any other
    verdict. A review never withdraws itself.
  - `binding` (`object` or `null`): Required for `approve` and `request-changes`; `null` for
    `withdraw`. Its fields are `record`, `head`, `target_tip` and `base`, each
    `"git-sha1:<40-hex>"`; `version` (`int`, `1..1000`); and `delta`, 64 lowercase hex digits.
  - `summary` (`string`): `1..8192` bytes of UTF-8 with no control characters but newline and tab.
  - `notes` (`array` of objects): `0..256` items; always empty for `withdraw`. Each has `side`
    (`"before"` or `"after"`), `path` (`1..4095` bytes of UTF-8, no empty, `.`, `..` or `.git`
    component, no component over 255 bytes, no control character), `blob` (`"git-sha1:<40-hex>"`),
    `lines` (`null` or `{ "start": <int>, "end": <int> }` with `1 <= start <= end <= 16777216`), and
    `body` (`1..8192` bytes, as `summary`).
  - `provenance` (`object` or `null`): `null` for a human's review. Otherwise `harness` and `model`
    (`1..256` bytes, no control characters), `settings` and `inputs` (64 lowercase hex digits, the
    SHA-256 of the generation settings and of the input manifest), and `input_tokens` and
    `output_tokens` (`null` or an `int` in `0..1000000000000`).
- **Binding:** `record` is the change record commit the reviewer read, and it names `version` with
  `head`. `target_tip` is the commit the version was judged against. `base` is the one merge base of
  `target_tip` and `head`. `delta` is the SHA-256 of the `valley-delta-v1` encoding from `base` to
  `head`. When `target_tip` and `head` have no merge base, or more than one, no binding exists and
  no review is made (`review.ErrNoBase`, `review.ErrAmbiguousBase`).
- **Verification (`review.Verify`):** Recomputes every part of the binding: the record names the
  version and head, and is the record of its own `seq` on the change's record ref when that ref is
  given; `target_tip` is a commit, on the target's history when the target's tip is given; `base` is
  the one merge base; the delta has the bound digest; and each note's `path` holds its `blob` on its
  side (`base` for `before`, `head` for `after`), with `lines` inside the file. It reads within a
  `delta.Budget` of bytes, tree entries and a deadline. An error wrapping `delta.ErrBudget` means
  the budget ran out, not that the binding is wrong. That includes a note's file larger than the
  budget's bytes, and a deadline that passes after the last read from git.
- **History and parents:** The ref points at the newest review commit. The first review commit's
  parents are `[record]`; a later review that judges a version has `[previous, record]`; a
  withdrawal has `[previous]`. `previous` is the history's head when the review was appended, and
  `record` is `binding.record`. A history holds at most 512 reviews (`MaxHistory`). A withdrawal
  names an earlier review of the same history and review name that is neither a withdrawal nor
  withdrawn already.
- **Appending (`review.Build`, `review.Publish`, `review.CheckAppend`):** `Build` writes the commit
  that appends a review to a given head, and returns `review.ErrRecorded` with the existing commit
  when the history holds the review already. `Publish` pushes it with
  `--force-with-lease=<ref>:<old>` and returns `review.ErrStale` when another append came first.
  `CheckAppend` decides one ref update for the push hook, which does not call it (`not built`). It
  admits exactly one new review commit on the old head, whose `reviewer` is the pusher. A review
  that judges a version must be under a review name the caller says the pusher may write, must be
  about a change the repository records, and its binding must verify. A withdrawal needs no grant of
  its name. It must be of the pusher's own review, or the pusher an operator, who may withdraw any
  review. It refuses every delete.

### Signed notes and attestation statement (`the-valley/attestation/v1`)

An attestation note wraps canonical line-oriented `the-valley/attestation/v1` statement text in a
signed note envelope (`golang.org/x/mod/sumdb/note` format) and is stored at
`refs/the-valley/attestations/<64-hex-tree-digest>/<8-hex-key-hash>`
([`note/note.go`](../note/note.go), [`note/statement/text.go`](../note/statement/text.go),
[`schema/attestation.cue`](../schema/attestation.cue)). That ref holds one signer's notes about one
tree, one `<check>/statement.note` per check. A push may add notes to it, and never changes or
removes one; `attest run --push` adds its notes to the ref the remote holds, and keeps the note the
ref already has for a check. A reader takes a note's check from `predicate.check.name`, not from its
path.

```text
the-valley/attestation/v1
subject.primary valley-tree-v1
subject.digest.git-sha1 99b5f2f7c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6
subject.digest.valley-tree-v1 73847e0b8c5a1e2f3d4b5a6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e
predicateType the-valley/check/pure/v1
predicate.check.name prose-format
predicate.check.runner nix
predicate.check.attribute prose-format
predicate.result passed
predicate.inputs.valley-inputs-v1 a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2
predicate.derivation.sha256 b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3
predicate.output.sha256 c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4

— operator WhFo+DGb1c/Fk6x7y8z9A0B1C2D3E4F5G6H7I8J9K0L1M2N3O4P5Q6R7S8T9U0V1W2X3Y4Z5a6b7c8d9e0f1g2h3i4g=
```

- **Note envelope, key hash, and verifier key:**
  - The signed payload (`text`) is valid UTF-8 with no ASCII control characters except `\n`
    (`0x0a`), ending with `\n`.
  - A blank line (`\n\n`; the parser splits at the last `\n\n` in the note) separates the statement
    text from one or more signature lines.
  - Each signature line has the form
    `— <signer-name> <base64(4-byte-key-hash || 64-byte-ed25519-signature)>\n`, opening with
    `U+2014 EM DASH` followed by a space (`"— "`). `<signer-name>` is non-empty valid UTF-8 with no
    whitespace, no control characters, and no `+`.
  - **Key hash (`KeyHash`):** The first 4 bytes (big-endian `uint32`, written as 8 lowercase hex
    digits in ref names and verifier keys) of
    `SHA-256(<signer-name> + "\n" + 0x01 + <32-byte-ed25519-pubkey>)`. Because `<signer-name>` is
    inside the key hash, the same Ed25519 public key under two different names produces two distinct
    verifier keys.
  - **Verifier key line (`known-signers`):**
    `<signer-name>+<8-hex-key-hash>+<base64(0x01 || 32-byte-ed25519-pubkey)>`.
- **Statement written form (`the-valley/attestation/v1`):**
  - Line 1 is `the-valley/attestation/v1`.
  - Every subsequent line is `<dot.separated.key> <value>\n`. There are no escape sequences; every
    leaf value is a non-empty string without ASCII control characters; empty objects and empty
    arrays are rejected; array indices are dense decimal integers starting at `0`.
  - Lines appear in the fixed `statementOrder`:
    1. `subject.primary` (always `valley-tree-v1`)
    2. `subject.digest.<scheme>` (sorted by `<scheme>`: `git-sha1`, `git-sha256`, `sha256`,
       `valley-inputs-v1`, `valley-tree-v1`)
    3. `predicateType` (`the-valley/check/pure/v1`, `the-valley/check/effectful/v1`, or
       `the-valley/integration/transfer/v1`)
    4. `predicate.*` (ordered per `predicateType` below)
    5. `provenance.*` (optional: `provenance.harness`, `provenance.model`,
       `provenance.prompt.<scheme>`, `provenance.context.<scheme>`,
       `provenance.delegation.<i>.principal`, `provenance.delegation.<i>.grant`)
- **Pure check predicate (`the-valley/check/pure/v1`; stored at `<check>/statement.note`):**
  - `predicate.check.name`, `predicate.check.runner` (`nix`), `predicate.check.attribute`
  - `predicate.result` (`passed` or `failed`)
  - `predicate.inputs.valley-inputs-v1` (64-hex SHA-256)
  - `predicate.derivation.sha256` (64-hex SHA-256 of the `.drv` file)
  - `predicate.output.sha256` (64-hex `valley-tree-v1` digest of the Nix build output path)
- **Effectful check predicate (`the-valley/check/effectful/v1`; stored at
  `<check>/statement.note`):**
  - `predicate.check.name`, `predicate.check.runner` (`command`), `predicate.check.command`
  - `predicate.environment` (default `"local"`)
  - `predicate.observedAt` (`YYYY-MM-DDTHH:MM:SSZ`)
  - `predicate.result` (`passed` or `failed`)

### Approval statement (`the-valley/approval/v1`)

An approval is a signed note whose text is an approval statement: an approver's key saying that one
recorded head of a change may land on a target. The `approval` command writes, signs and verifies
them ([`approval/`](../approval/statement.go)). The statement, its signing and its verification are
`implemented`, and so are storing an approval at `refs/the-valley/approvals/main/c-<change-id>`
([Ref layout](#ref-layout-permissions-and-object-bounds)), publishing the approval signers files and
the instance identity at `refs/the-valley/signers`, and signing approvals in
[`valley approve`](#valley-approve) and review's `[a]pprove`. A gate that refuses a landing without
an approval is `not built`.

```text
the-valley/approval/v1
instance 5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f5f
project app
target main
change nxvpwlkmqtsrzyoukklnpmqrstuvwxyz
version 2
head git-sha1:2222222222222222222222222222222222222222
record git-sha1:3333333333333333333333333333333333333333
principal operator
issued 2026-11-06T00:43:26Z

— operator EF0F5PFxzXr1GG3aE0XrARCy/b7ePYduOTJR9VvPRiLb7vje5gECMZA/DRi/M7ZyaAD1Hn9iO1CpjA/OI02hJRyhfwE=
```

- **Written form.** The attestation's line form: the type line `the-valley/approval/v1`, then these
  nine lines in this order, each a key, one space and a value, and a closing newline. A line
  missing, added, repeated or out of place, or a value in any other spelling, is refused.
  - `instance`: the instance's identity, 64 lowercase hex digits (below).
  - `project`: the project's name, at most 64 bytes, as the registry schema spells one.
  - `target`: the branch the change lands on.
  - `change`: the change ID, 32 letters from `k` to `z`.
  - `version`: the version whose head was approved, `1` to `1000`, with no leading zero.
  - `head`: that version's head commit, `git-sha1:` and 40 lowercase hex digits.
  - `record`: the change-record commit the approver read, written the same way.
  - `principal`: who approves: the principal their approval key is listed under.
  - `issued`: when the statement was made, `YYYY-MM-DDTHH:MM:SSZ` in UTC. It is kept for the record.
    A statement carries no expiry, and nothing judges an approval by its age.
- **Bound.** A statement is at most 1024 bytes, and a note at most 2048. A statement over the bound
  is refused before any key signs it, and the error names the bound. 1024 bytes is the most the PIV
  signer is held to.
- **Envelope.** The note format of
  [Signed notes](#signed-notes-and-attestation-statement-the-valleyattestationv1), with exactly one
  signature line, named by the statement's principal. The signature covers the whole statement text;
  nothing is hashed first.
- **Instance identity.** SHA-256, in lowercase hex, over the line `valley-instance-v1`, the line
  `object-format <sha1|sha256>`, and one line `root <id>` for each root commit of the instance
  repository's integrated tip, sorted bytewise, each line ending in a newline. Repositories sharing
  that history, project names and approval keys share approvals: a clone shares the identity, and
  integrating an unrelated root changes it. `integrator publish-signers` derives it from the
  instance repository's `refs/heads/main`, refuses a shallow repository, and publishes it as
  `instance-id`.
- **Verifying.** A note verifies under a set of approval keys, the lines of an
  [approval signers file](#approval-signers-files), when its one signature is by one of those keys,
  its text is an approval statement in its written form, and the key's principal is the statement's
  `principal`. A software key's approval verifies under `approval-signers` and is refused under
  `approval-signers-hardware`, which lists only hardware keys.

```sh
approval statement --instance HEX --project app --target main --change ID --version 2 \
  --head git-sha1:HEX --record git-sha1:HEX --principal operator > a.statement
approval sign --piv a.statement b.statement      # or --key FILE for a software key
approval verify --signers approval-signers-hardware a.statement.note b.statement.note
```

- **`approval statement`** writes a statement to stdout. `--issued` defaults to now.
- **`approval sign`** reads every statement file and holds it to the written form and the bound
  before any key is used, then signs each as its principal and writes `<file>.note`. It opens each
  note under the signing key before writing it. Signing stops at the first failure, keeps the notes
  already written, and lists the statements not signed.
  - `--key FILE` signs with an unencrypted OpenSSH Ed25519 key.
  - `--piv` signs with the key in a YubiKey's PIV slot: `--slot` (default `9c`; also `9a`, `9d`,
    `9e`, `82` to `95`) on the first reader whose name holds `--reader`. Where the package has no
    PIV signer (any platform but Linux), `--piv` is refused before any statement is read:
    `hardware signing is not available on this platform`.
- **`approval verify`** opens each note under the keys in `--signers` and prints who approved which
  change, version and head. It fails when any note does not verify, and when the file lists no key.

#### The PIV session signer (`valley-piv-signer`)

`approval sign --piv` signs through `valley-piv-signer`, a small C program on libykpiv packaged with
the command ([`approval/piv/`](../approval/piv/valley-piv-signer.c)). It holds the YubiKey for the
whole run, so a list of statements asks for the PIN once and the key's touch policy asks for a touch
on every signature. The Go programs link no smart card library.

- **Key.** The helper reads the slot's attestation certificate, so the slot must hold a key
  generated on the YubiKey. The command signs with the key it attests to, and reads the key's PIN
  and touch policy from it.
- **Exclusive.** The helper connects to the YubiKey in exclusive mode, so no other program can send
  it a command while the PIN is verified. A program already using the YubiKey, such as `scdaemon`,
  keeps the run from starting until it lets go. A YubiKey reset or removed during the run ends it;
  the next run asks for the PIN again.
- **Every exit resets it.** The run ends by resetting the YubiKey, which forgets the verified PIN,
  also after `Ctrl-C`, `SIGTERM`, `SIGHUP`, or a closed pipe. `SIGKILL` cannot be caught and leaves
  the PIN verified until the YubiKey is reset or removed.
- **PIN.** The helper asks on the controlling terminal, with echo off and job control held until the
  PIN is read. The PIN never appears in arguments, the environment, a pipe, or a log, and the helper
  can be neither traced nor dumped. It is asked for at the first signature of a run. For a key whose
  PIN policy is `always`, it is asked for before every signature, and for one whose PIN policy is
  `never`, not at all.
- **Refusals end the run.** A PIN the YubiKey refuses is reported with the tries left and never sent
  again. An empty PIN, end of input or `Ctrl-C` cancels. A PIN that is not 6 to 8 characters is not
  sent. A signature not touched in time, a signature refused for want of a verified PIN, a device
  that went away, or no terminal to ask on each end the run with the statements not signed listed.
- **Requirements.** A running PC/SC service (`pcscd`) and a YubiKey with Ed25519 PIV support
  (firmware 5.7 or later).
- **Trying it on a YubiKey.** The unit tests reach no device, so these are tried by hand:
  - signing `approval/testdata/largest.statement`, 1024 bytes, takes the PIN once and a touch;
  - while a run waits at the PIN prompt, `ykman piv info` cannot reach the YubiKey;
  - after `Ctrl-C` at the touch, the next run asks for the PIN again;
  - `kill -TERM` or `kill -USR1` sent to the helper while it waits at the PIN prompt, or between
    statements, ends the run at once with echo restored, and the next run asks for the PIN again.

### Canonical digest manifests (`valley-tree-v1`, `valley-inputs-v1`, `valley-delta-v1`)

the-valley uses three canonical SHA-256 manifest formats for trees, pure check inputs, and
version-to-version file deltas, plus a 16-hex evidence fingerprint
([`attest/digest.go`](../attest/digest.go), [`delta/delta.go`](../delta/delta.go),
[`change/id.go`](../change/id.go)).

```text
valley-tree-v1
100644 e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 12 greeting.txt
```

1. **`valley-tree-v1`:**
   - **Purpose:** Content-addressed 64-hex SHA-256 digest of a git tree or filesystem output tree,
     independent of commit metadata.
   - **Encoding:** Header `"valley-tree-v1\n"`, followed by one line per file or symlink entry
     across the tree, sorted ascending by raw `<path>` bytes:
     `<mode> <64-hex-sha256-of-content> <decimal-byte-length-of-path> <path>\n`
   - **Modes and content:** `100644` (regular file), `100755` (executable file), or `120000`
     (symlink, whose hashed content is the symlink target bytes). Directory entries are omitted
     (implied by file paths), and submodules (`160000`) are refused.
2. **`valley-inputs-v1`:**
   - **Purpose:** 64-hex SHA-256 digest of the set of Nix store paths referenced by a pure Nix
     check's `.drv` (`nix-store --query --references <drv>`).
   - **Encoding:** Header `"valley-inputs-v1\n"`, followed by one line per input name, sorted
     bytewise ascending and deduplicated: `<decimal-byte-length-of-name> <name>\n`
3. **`valley-delta-v1`:**
   - **Purpose:** 64-hex SHA-256 digest of the whole-file changes between a pre-tree `T` and a
     post-tree `R`, used by `valley review` (`status/compare.go`) to check whether two versions of a
     change make the exact same modifications to their respective merge bases.
   - **Encoding:** Header `"valley-delta-v1\n"`, followed by one line per path whose entry differs
     between `T` and `R`, sorted bytewise ascending by `<path>`:
     `<decimal-byte-length-of-path> <path> <pre-image> <post-image>\n` Each image is `-` when the
     path is absent on that side, or `<mode> <64-hex-sha256>` (`100644`, `100755`, or `120000`).
     Both trees are validated for Linux checkout safety (modes in `{100644, 100755, 120000, 40000}`,
     no empty/`.`/`..`/case-insensitive `.git` segments, component names `<= 255` bytes, non-empty
     symlink targets `<= 4,095` bytes without NUL).
   - **Bounded reading:** `delta.BetweenWithin` gives the same delta as `delta.Between` within a
     `delta.Budget`: bytes read and paths built, tree entries visited (a shared subtree once per
     path that names it), and a deadline, all required. It asks for each object's type and size
     before its content, kills git at the deadline, and fails with an error wrapping
     `delta.ErrBudget` at the first bound crossed. `review.Verify` recomputes a review's binding
     with it.
4. **Evidence fingerprint:**
   - **Purpose:** 16-hex-character fingerprint of all attestation refs in a repository, recorded in
     outcome records so the integrator and `valley status` know whether new evidence has arrived
     since the last pass.
   - **Encoding:** First 16 lowercase hex characters (8 bytes) of `SHA-256` over `<ref> <oid>\n` for
     every ref under `refs/the-valley/attestations/`, sorted by `<ref>` (`e3b0c44298fc1c14`, the
     SHA-256 prefix of the empty string, when no attestation refs exist).

### Integrator transfer statement (`the-valley/integration/transfer/v1`)

When a change lands, the integrator signs a transfer statement
(`predicateType: "the-valley/integration/transfer/v1"`) before advancing `main`. It stores the
statement under `refs/the-valley/attestations/<landed-tree-digest>/<integrator-key-hash>`, at a path
split from the landed commit's 40-hex ID: its first two hex digits, its next two, and the rest. For
a landing as `88a4e1f0…d6e7` the path is `transfer.d/88/a4/e1f0…d6e7.note`. Countersigned
`<check>/statement.note` copies go under
`refs/the-valley/attestations/<attested-tree-digest>/<integrator-key-hash>`
([`change/evidence.go`](../change/evidence.go),
[`integrator/transfer.go`](../integrator/transfer.go),
[`integrator/refs.go`](../integrator/refs.go),
[`schema/attestation.cue`](../schema/attestation.cue)). Both refs move in the landing's one ref
transaction.

A tree that lands more than once keeps one statement per landing. Storing a landing adds its notes
to the ref and keeps every note already there that the landing does not write: the statements of
other landings, and every other path. The two levels of directories keep each tree small.
`valley status` and `valley changes` read the statements at these paths, and a single
`transfer.note` at the top of the tree, where the integrator kept one statement before it kept one
per landing.

Before the landing's transaction, the integrator checks every tree it would write against every
bound in [the ref layout](#project-storage-ref-layout-and-bounds): the depth, the entries in one
tree and in all the ref's trees, the bytes of each tree object, the bytes of each note, and the
bytes of all of them together. A tree past any bound refuses the landing with an error naming that
bound, and nothing lands. So another host's hook can read every tree the integrator writes. The hook
and the integrator take the bounds from one place, [`change/evidence.go`](../change/evidence.go).

The bounds also limit how often one tree can land. `transfer.d` is one tree, so it holds at most 64
first-byte directories. A landing that would add a 65th is refused, which takes 65 or more landings
of one identical tree. When the landed tree is also the attested tree, its ref holds the
countersigned notes as well, and the bound of 256 entries in all can refuse a landing sooner.

```text
the-valley/attestation/v1
subject.primary valley-tree-v1
subject.digest.git-sha1 88a4e1f0b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7
subject.digest.valley-tree-v1 73847e0b8c5a1e2f3d4b5a6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e
predicateType the-valley/integration/transfer/v1
predicate.change c-nxvpwlkmqtsrzyoukklnpmqrstuvwxyz
predicate.target refs/heads/main
predicate.base.valley-tree-v1 73847e0b8c5a1e2f3d4b5a6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e
predicate.policy.git-sha1 55d1c2b3a4f5e6d7c8b9a0f1e2d3c4b5a6f7e8d9
predicate.policy.sha256 d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5
predicate.checks.0.name prose-format
predicate.checks.0.rule unmoved
predicate.checks.0.evidence.sha256 f1e2d3c4b5a6f7e8d9c0b1a2f3e4d5c6b7a8f9e0d1c2b3a4f5e6d7c8b9a0f1e2

— integrator R7S8T9U0V1W2X3Y4Z5a6b7c8d9e0f1g2WhFo+DGb1c/Fk6x7y8z9A0B1C2D3E4F5G6H7I8J9K0L1M2N3O4P5Q6h3i4g=
```

- **Subject and predicate fields:**
  - `subject.primary`: `"valley-tree-v1"`.
  - `subject.digest.git-sha1`: The landed commit SHA-1 on `refs/heads/main`.
  - `subject.digest.valley-tree-v1`: The 64-hex `valley-tree-v1` digest of the landed commit's tree.
  - `predicateType`: `"the-valley/integration/transfer/v1"`.
  - `predicate.change`: Request name (`c-<change-id>` or `<branch-request-name>`).
  - `predicate.target`: Full target ref name (`refs/heads/main`).
  - `predicate.base.valley-tree-v1`: The 64-hex `valley-tree-v1` digest of the approved head's tree
    (equal to `subject.digest.valley-tree-v1` when `main` did not move or merged to the identical
    tree). It is not always the subject of the cited evidence: each cited note carries its own
    subject, which on a moved landing may be the landing tree.
  - `predicate.policy.git-sha1` and `predicate.policy.sha256`: The target tip commit SHA-1 from
    which the project policy was read and the 64-hex SHA-256 digest of the composed policy
    rendering.
  - **Either `predicate.checks.<i>.*` (when >= 1 check was required) or `predicate.required none`
    (when 0 checks were required; never both):**
    - `predicate.checks.<i>.name`: Check name (`^[a-z0-9][a-z0-9-]*$`).
    - `predicate.checks.<i>.rule`: `"unmoved"` (landed tree equals the tree the cited note attests:
      the change's tree, or on a moved landing the landing tree itself), `"closure"` (pure check
      whose `valley-inputs-v1` and derivation `sha256` on the landed tree matched the attested
      note's), or `"untouched"` (effectful check whose requiring path classes were untouched by
      `base..tip` on `main` and whose `observedAt` age is within `validity`).
    - `predicate.checks.<i>.evidence.sha256`: 64-hex SHA-256 of the signed statement text in the
      attestation note the check stood on: the contributor's note about the change's tree, or a note
      about the landing tree.
    - `predicate.checks.<i>.inputs.valley-inputs-v1`: Present when `rule == "closure"`; the
      recomputed 64-hex `valley-inputs-v1` digest on the landed tree.

### Integrator outcome record (`refs/the-valley/integration-outcomes/<target>/<request>`)

After judging an integration request, the integrator writes a single-line blob at
`refs/the-valley/integration-outcomes/main/<request>` recording the head, target tip, evidence
fingerprint, and decision ([`integrator/refs.go`](../integrator/refs.go),
[`rebase/outcome.go`](../rebase/outcome.go)). For a landing, it writes the record in the landing's
ref transaction, with the landing record beside it.

```text
2222222222222222222222222222222222222222 3333333333333333333333333333333333333333 9a8b7c6d5e4f3a2b land
```

- **Format:**
  `<head-oid> <target-tip-oid> <16-hex-evidence-fingerprint> <decision>[ <failed-at-rfc3339>]\n`
  - `<head-oid>` and `<target-tip-oid>`: 40-hex SHA-1 (or 64-hex SHA-256) commit object IDs.
  - `<16-hex-evidence-fingerprint>`: First 16 hex digits of SHA-256 over sorted `<ref> <oid>\n`
    lines under `refs/the-valley/attestations/`.
  - `<decision>`: One of:
    - `land`: The change landed on `<target>`, and its integration request ref was consumed.
    - `stale`: The change conflicted with `<target>` or required check evidence was missing,
      expired, or did not transfer; the request ref remains standing.
    - `reject`: Attestation note or statement failed cryptographic or schema verification; the
      request ref remains standing.
    - `refused-not-ready`: The change record (or a change whose version head is brought by the
      request) is not `ready`, or a `c-<id>` request's head is not listed in the change's
      `versions`; the request ref remains standing and is reconsidered on every integrator pass.
    - `refused-merge`: The commits between the merge base with `<target>` and `<head-oid>` include a
      merge commit; the request ref remains standing and is reconsidered on every integrator pass.
    - `refused-approval`: The request holds no approval the integrator accepts. Readers recognise it
      (`implemented`); an integrator that writes it is `not built`.
    - `voided-withdrawn`: The change record was `withdrawn` when the integrator pass ran, and the
      integrator deleted the pending request ref.
    - `failed`: An internal error occurred during the pass. Requires the 5th field
      `<failed-at-rfc3339>` (`YYYY-MM-DDTHH:MM:SSZ`). The integrator retries a `failed` request on
      the same `(head, tip, evidence)` tuple and the same inputs after `retryFailedAfter = 10m`. Any
      unparseable outcome blob is treated by readers as `decision: "unknown"` (`outcome-unreadable`
      in `valley status`).

### Integrator inputs record (`refs/the-valley/integration-inputs/<target>/<request>`)

The inputs record says what the integrator read of the floor and the accepted signers when it wrote
the outcome record of the same name ([`integrator/inputs.go`](../integrator/inputs.go)). Only the
integrator reads it. The outcome record keeps its format, so its readers are unaffected.

```text
cd6862621ba641adedb7d0ca1d86316d9b512de8c0f5c5225c1ad27d59a5e4aa d93a2e26f9a94ab4ddeeaef61a375784cc5df95d
```

- **Format:** `<inputs-digest> <outcome-blob-oid>\n`.
  - `<inputs-digest>`: 64 lowercase hex digits of SHA-256 over these lines, or `unread` when an
    input did not read:
    - `floor <name> <sha256>` for each `*.cue` document of the floor, the documents the verdict
      composes, in name order;
    - `known-signers <sha256>` of the known-signers file, read at the start of the pass;
    - `signer-projects <sha256>` of the signer projects file as read when the integrator started, or
      `signer-projects none` when it was given none;
    - `project <name>` and `signer <name>`, the project a signer counts in and the integrator's own
      signing name.
  - `<outcome-blob-oid>`: the object ID of the outcome record blob written in the same ref
    transaction.
- **Standing answer** (`implemented`): a `land`, `stale` or `reject` outcome stands only while the
  head, the target tip, the evidence fingerprint and the inputs digest all match the pass. A
  `failed` outcome stands on the same match for `retryFailedAfter`. Refusals and voidings never
  stand.
- **An unread input** (`implemented`): when the floor or the known-signers file does not read, the
  integrator judges no request that no rule refuses. It records `failed` with `unread` as the
  digest. That failure stands for `retryFailedAfter`, and once the input reads, the digest differs
  and the request is judged again at once.
- **When the record does not match:** an inputs record that is missing, does not parse, or names
  another blob matches no digest, so the request is judged again. A landing and a voiding write the
  outcome record without one, and so does an integrator from before inputs records existed. Each
  pending request with such a record is judged, and reported, once more.
- **Over-invalidation:** any change to the known-signers file judges every pending request again,
  including a change to a key that verifies none of their notes. So does any change to a floor
  document.
- **The signer projects file** (`implemented`): it is read once, at start. A change to it takes
  effect when the integrator restarts. The host passes it as a store path on the command line, so a
  changed list restarts the controllers (`implemented`, in the host module), and the first pass
  after the restart judges every pending request again.

### Integrator landing record (`refs/the-valley/integration-landings/<target>/<head>`)

For every head it lands, the integrator writes a commit with no parent at
`refs/the-valley/integration-landings/main/<head>`, in the landing's ref transaction
([`change/landing.go`](../change/landing.go), [`integrator/refs.go`](../integrator/refs.go)). Its
tree holds one blob, `landing`:

```text
landed 88a4e1f0b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7
request c-nxvpwlkmqtsrzyoukklnpmqrstuvwxyz
head 2222222222222222222222222222222222222222
```

- **Format:** exactly three lines, in this order, each `<key> <value>\n`.
  - `landed`: the commit the head landed as on `<target>`, as a full lowercase object ID.
  - `request`: the request name it landed under (`c-<change-id>` or `<branch-request-name>`).
  - `head`: the head that landed, as a full lowercase object ID. It is the ref's last segment too.
- **Commit:** the integrator's signing name is author and committer, at
  `integrator@the-valley.invalid`, dated as the landed commit's committer, so a retried landing
  writes the identical commit. The message is `<request> landed as <landed>`.
- **Readers:** a client binds a transfer statement to the exact head that landed with this record
  when origin holds one for the head, and with the outcome record otherwise (see
  [Listing changes](./architecture.md#listing-changes)). A record that does not parse binds nothing.

The outcome record is kept per request name, so the next version of a change to land under the same
name replaces it. The landing record is kept per head, so that later landing leaves it in place.

### Plan graph and knots (`refs/the-valley/knots`)

The plan graph lives at the exact ref `refs/the-valley/knots` as a linear chain of commits (`P = []`
on create, `P = [old]` on update) whose tree holds canonical Markdown files with YAML frontmatter
for knots and comments ([`knot/contract.go`](../knot/contract.go),
[`knot/canon.go`](../knot/canon.go), [`knot/model.go`](../knot/model.go)). Knots take their name
from the knotted cords used to keep records before writing.

```markdown
---
type: outcome
id: oc-c12d4ed
status: open
title: "Publish the CLI reference"
created: 2026-10-19
created_by: "operator"
parent: oc-7654321
owner: "operator"
blocked_by: ["app:oc-0123456", bd-89abcde]
changes: ["valley:the-valley/nxvpwlkmqtsrzyoukklnpmqrstuvwxyz"]
---

Write `docs/reference.md` and link it from [[oc-7654321]].
```

- **Tree layout and filenames:**
  - Knot files (`100644`, `<= 64 KiB`, `<= 5,000` knots total):
    - `outcomes/oc-<7-hex>-<slug>.md` (`type: outcome`, statuses: active `open`, `in-progress`;
      terminal `done`, `abandoned`)
    - `bugs/bd-<7-hex>-<slug>.md` (`type: bug`, statuses: active `open`; terminal `closed`)
    - `ideas/ida-<7-hex>-<slug>.md` (`type: idea`, statuses: active `raw`, `exploring`, `adopted`;
      terminal `graduated`, `superseded`, `discarded`)
    - `questions/qn-<7-hex>-<slug>.md` (`type: question`, statuses: active `open`; terminal
      `answered`, `dropped`)
  - `<slug>` matches `^[a-z0-9]+(-[a-z0-9]+)*$` (`1..48` bytes, `MaxSlug = 48`), and `<id>` is
    `<prefix>-` followed by the first 7 lowercase hex digits of `SHA-256(<slug>)`. Every knot must
    have `created > "2026-08-05"` (`IDRuleCutoff`).
  - Comment files (`100644`, `<= 16 KiB`, `<= 20,000` comments total):
    - `comments/<knot-id>/<YYYYMMDDTHHMMSSZ>-<16-hex-op>.md`. A comment's ID is its filename without
      `.md` (`<YYYYMMDDTHHMMSSZ>-<16-hex-op>`). Because comment files are never moved or deleted, a
      comment's ID never changes.
    - Frontmatter between `---` fences starts with `author: "<principal>"`. An edited comment
      follows `author` with `edited: "<YYYY-MM-DDTHH:MM:SSZ>"` and `edited_by: "<principal>"`, in
      that order. Each value is a JSON string. `edited` and `edited_by` must appear together or not
      at all (`RuleProvenance`); an unedited comment has only the `author` line. A blank line and a
      required non-empty Markdown body follow the closing `---`.

      ```markdown
      ---
      author: "alice"
      edited: "2026-10-25T15:00:00Z"
      edited_by: "operator"
      ---

      Moved to bd-89abcde.
      ```

- **Canonical text and body rules:**
  - Every knot and comment file must be valid UTF-8 with no control characters except `\n` (`0x0a`)
    and `\t` (`0x09`), and no `U+FFFE` or `U+FFFF` (`RuleText`).
  - Frontmatter opens with `---\n` on line 1 and closes with `---\n`. When a knot has a non-empty
    body, the body is separated from the closing `---\n` by exactly one blank line (`\n`), has no
    leading or trailing blank lines, and ends with a single `\n`; when the body is empty, the file
    ends immediately after the closing `---\n` (`RuleCanonical`).
- **Commit rules:**
  - Commit size `<= 16 KiB`, `<= 32` changed paths per commit, `Committer` name must equal the
    pushing principal, and the commit message must end with the trailer
    `Valley-Op: <16-lowercase-hex>`.
  - No knot or comment file may be deleted, and a knot's `id`, `type`, `created`, and `created_by`
    are immutable after creation. On a newly created knot or comment, `created_by` / `author` must
    equal the pushing principal, and a new comment may not include `edited` or `edited_by`.
  - A push that modifies an existing comment file is an edit. The edited comment must keep its
    original `author`, include both `edited` and `edited_by`, and set `edited_by` to the pushing
    principal. The hook admits an edit only from the comment's `author` or from a principal holding
    the `approve` grant (also accepted as `request`)
    ([`valleyhook/knots.go`](../valleyhook/knots.go)). Neither the hook nor the CLI compares
    `edited` against a clock or against the comment's previous `edited` value.
- **Canonical frontmatter fields in required order:**

| Order | Field            | Allowed types                | Encoding          | Required / rules                                                                                                                                                                                                   |
| :---- | :--------------- | :--------------------------- | :---------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1     | `type`           | all                          | bare token        | Always (`outcome`, `bug`, `idea`, `question`).                                                                                                                                                                     |
| 2     | `id`             | all                          | bare token        | Always (`^(oc\|bd\|ida\|qn)-[0-9a-f]{7}$`).                                                                                                                                                                        |
| 3     | `status`         | all                          | bare token        | Always (must belong to `type`'s status list).                                                                                                                                                                      |
| 4     | `title`          | all                          | JSON string       | Always (`1..200` bytes, no newlines/tabs).                                                                                                                                                                         |
| 5     | `created`        | all                          | bare token        | Always (`YYYY-MM-DD`, `> 2026-08-05`).                                                                                                                                                                             |
| 6     | `created_by`     | all                          | JSON string       | Always (principal name, `<= 64` bytes).                                                                                                                                                                            |
| 7     | `source`         | all                          | JSON string       | Optional (`1..200` bytes).                                                                                                                                                                                         |
| 8     | `parent`         | all                          | bare token        | Optional; must name a local `outcome` (`oc-<7-hex>`) in the same graph; `parent` edges may not form a cycle.                                                                                                       |
| 9     | `owner`          | all                          | JSON string       | Optional (principal name, `<= 64` bytes).                                                                                                                                                                          |
| 10    | `blocked_by`     | `outcome`, `bug`             | flow list `[...]` | Always written on `outcome` and `bug` (`[]` when empty); up to 64 sorted, deduplicated items: bare local `<id>` (must exist in graph; local `blocked_by` edges may not form a cycle) or quoted `"<project>:<id>"`. |
| 11    | `claimed_by`     | `outcome`, `bug`             | JSON string       | Optional (`<= 64` bytes); must be paired with `claimed_at`.                                                                                                                                                        |
| 12    | `claimed_at`     | `outcome`, `bug`             | JSON string       | Optional (`YYYY-MM-DDTHH:MM:SSZ`); must be paired with `claimed_by`.                                                                                                                                               |
| 13    | `changes`        | `outcome`, `bug`, `question` | flow list `[...]` | Optional (omitted when empty); up to 64 sorted, deduplicated JSON strings (`<= 256` bytes each) matching `valley:<project>/<32-letter-change-id>` or `https://github.com/<org>/<repo>/pull/<n>`.                   |
| 14    | `target`         | `outcome`, `bug`             | JSON string       | Optional (`<project>` or `<project>:<id>`).                                                                                                                                                                        |
| 15    | `graduated_into` | `idea`                       | bare token        | Required when `status == "graduated"` and forbidden otherwise; must name an existing local `outcome` (`oc-*`) or `question` (`qn-*`) in the live plan graph.                                                       |

### CLI JSON outputs

Five `--json` commands emit versioned JSON documents for scripts and front ends.

#### `valley-status/v1`

`valley status --json <change>` emits one `valley-status/v1` object on a single line.

```json
{
  "schema": "valley-status/v1",
  "change": "greeting",
  "request_name": "c-nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "target": "main",
  "target_tip": "3333333333333333333333333333333333333333",
  "head": "2222222222222222222222222222222222222222",
  "request": {
    "ref": "refs/the-valley/integration-requests/main/c-nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
    "commit": "2222222222222222222222222222222222222222"
  },
  "outcome": null,
  "state": "awaiting-decision",
  "change_id": "nxvpwlkmqtsrzyoukklnpmqrstuvwxyz",
  "handle": "nxvp",
  "version": 2,
  "title": "Add greeting helper",
  "owner": "operator",
  "landing": "not-landed",
  "restack": null,
  "knots": [
    {
      "id": "oc-c12d4ed",
      "type": "outcome",
      "status": "open",
      "title": "Publish the CLI reference"
    }
  ]
}
```

- **Fields:**
  - `schema`: `"valley-status/v1"`.
  - `change` (`string`): Branch name (from the active version's `branch`, or the queried branch
    name).
  - `request_name` (`string`): `c-<change_id>` for a recorded change, or `<branch>` with `/`
    replaced by `-`.
  - `target` (`string`): `"main"`.
  - `target_tip` (`string`): Current commit OID of `refs/heads/main` on `origin`.
  - `head` (`string` or `null`): Active version head OID (or remote branch tip / request / outcome
    head for an unrecorded branch).
  - `request` (`object` or `null`): `{ "ref": <string>, "commit": <oid> }` when a request ref exists
    on `origin`.
  - `outcome` (`object` or `null`):
    `{ "decision": <string>, "head": <oid or null>, "tip": <oid or null>, "failed_at": <rfc3339 or null> }`
    when an outcome ref exists on `origin`.
  - `state` (`string`): One of `integrated`, `integrated-recorded`, `outdated-request`,
    `outcome-unreadable`, `voided-withdrawn`, `not-requested`, `awaiting-decision`,
    `awaiting-new-decision`, `stale`, `rejected`, `refused-not-ready`, `refused-merge`,
    `refused-approval`, or `failed`.
  - `change_id`, `handle`, `title`, `owner`, `landing` (`string` or `null`) and `version` (`int` or
    `null`): Populated for a recorded change (`landing` is `"landed"`, `"landed-recorded"`,
    `"uncertain"`, or `"not-landed"`); `null` for an unrecorded branch. Once the change has landed
    as any version, `landing` is that version's and `landed_version` (`int` or `null`) names it.
  - `restack` (`object` or `null`):
    `{ "ref": <string>, "commit": <oid>, "current": <bool>, "report": <RestackReport> }` when the
    change has a valid restack report on `origin`.
  - `knots` (`array` of `{ "id", "type", "status", "title" }`): Knots in `refs/the-valley/knots`
    whose `changes` field links `valley:<project>/<change_id>`, active knots first (`[]` when none
    or for an unrecorded branch).

#### `valley-changes/v1` and `valley-pending/v1`

`valley changes --json` emits `valley-changes/v1`, and `valley pending --json` emits
`valley-pending/v1` using the same repository and change structure.

```json
{
  "schema": "valley-pending/v1",
  "host": "git@valley.example",
  "host_sources": [],
  "repos": [
    {
      "repo": "demo",
      "url": "git@valley.example:demo",
      "error": null,
      "changes": [],
      "drafts": [],
      "branches": [
        {
          "branch": "scratch",
          "head": "5555555555555555555555555555555555555555"
        }
      ]
    }
  ]
}
```

- **Top-level fields:**
  - `schema`: `"valley-changes/v1"` or `"valley-pending/v1"`.
  - `host` (`string`): Host prefix derived from `origin`'s URL (URL minus the final `/<repo>` or
    `:<repo>` segment).
  - `host_sources` (`array`, **present only in `valley-pending/v1`**): Sources the collector reports
    as `"failed"`, `"stale"`, or `"unavailable"`. Each entry has `source`, `state`, and `reason`
    strings. `reason` is the collector's one-line detail. `units` is an array of all failing unit
    names, or `[]` when none are failing. `host_sources` is `[]` when no source matches, the caller
    lacks `observe`, or the host has no collector.
  - `repos` (`array` of repository objects):
    - `repo` (`string`), `url` (`string`), `error` (`string` or `null`). When `error` is non-null,
      `changes` and `branches` are `[]` (and `drafts` is `[]` in `valley-pending/v1`).
    - `changes` (`array` of `jsonChange`): In `valley-changes/v1`, all recorded changes in every
      state (ordered by Change ID). In `valley-pending/v1`, only `ready` changes that have not
      landed as any version (`landed_version` is `null`).
    - `drafts` (`array` of `jsonChange`, **present only in `valley-pending/v1`**): Changes whose
      recorded `state` is `"draft"`. Omitted (`omitempty`) in `valley-changes/v1`.
    - `branches` (`array` of `{ "branch": <string>, "head": <oid> }`): Remote branches on `origin`
      (other than `main`) not reachable from `main`, not equal to any recorded change's active
      version head, and not reachable from the head of any landed version.
- **`jsonChange` fields:**
  - `change_id`, `handle`, `target`, `owner`, `state`, `record` (record commit OID), `seq`,
    `active`.
  - `versions` (`array` of
    `{ "n", "head" (40-hex OID without git-sha1: prefix), "title", "branch", "uploader", "landing" ("landed"|"landed-recorded"|"uncertain"|"not-landed"), "landed_commit" (<oid or null>), "request" ({"ref","commit"} or null), "outcome" ({"decision","head","tip"} or null) }`).
    With `--checks`, the active version of a ready change or a draft that has not landed as any
    version also carries [`checks`](#version-checks); in `valley-pending/v1`, a draft's only with
    `--drafts`.
  - `landed_version` (`int` or `null`) and `landed_commit` (`<oid>` or `null`): The version the
    change landed as, and that version's `landed_commit`, with the meaning of `valley-status/v1`'s
    `landed_version`. The change has landed as the newest version whose `landing` is `landed` or
    `landed-recorded`, even while a later version is active: that later version is no work left to
    land. Both are `null` while no version has landed, and while the active version's head reaches
    an earlier version's landing: that version was made on a `main` that holds the landing, and is
    the change's next round.
  - `approved` (`boolean`, **present only on `changes` in `valley-pending/v1`**): Whether the active
    version has an integration request at its head.
  - `conflicts` (`array` of `{ "change_id", "handle", "paths", "paths_total" }`, **present only on a
    `ready` change that has not landed**): The project's other such changes whose merge with this
    one conflicts, as [`valley pending`](#valley-pending) compares them. `paths` lists the first
    conflicted paths in sorted order, as many as the client cache keeps (about 4 KiB) and leaving
    out any that is not UTF-8; `paths_total` counts them all, so `paths` is cut when it is greater.
  - `conflicts_unknown` (`array` of `{ "change_id", "handle", "why" }`, **present wherever
    `conflicts` is**): The other changes this one was not compared with, so a missing answer never
    reads as a clean one. `why` is `"awaiting restack"` (a head is not on `main`'s tip),
    `"past the bound"` (the listing had run its 64 merges) or `"merge failed"` (the merge did not
    run or its report did not parse, said on stderr). A change in neither array does not conflict.
    Layers of one stack are in neither.
  - `includes` (`array` of `string`): Change IDs of other changes that have not landed as any
    version and whose active version head is a strict ancestor of this change's active version head
    in `main..head`. A change that has landed is never named, even though `valley-changes/v1` still
    lists it.
  - `restack` (`jsonRestack` or `null`) and `knots` (`array` of
    `{ "id", "type", "status", "title" }`).

##### Version checks

`checks` says whether the checks a ready change's or a draft's active version requires have passed.
It is the state of the evidence the integrator would judge each check by. A client reads it to see a
failed check as soon as the host's check worker records it. Evidence is about a tree, so a draft
readied at the same head carries the same `checks`.

```json
"checks": {
  "state": "failed",
  "tree": "<valley-tree-v1 digest of the head's tree>",
  "required": [
    {"name": "valley-request", "state": "failed", "signer": "<signer>+<key hash>", "why": "its predicate.result is \"failed\", not \"passed\""},
    {"name": "integrator-unit", "state": "passed", "signer": "<signer>+<key hash>"},
    {"name": "web-unit", "state": "pending"},
    {"name": "live-ok", "state": "other"}
  ]
}
```

- **Fields:**
  - `state` (`string`): `"failed"` when any required check failed, else `"pending"` when any is
    pending, else `"passed"`.
  - `tree` (`string`): The `valley-tree-v1` digest of the head's tree, without its scheme. The
    evidence is about this tree.
  - `required` (`array`): Each check the policy requires of the version, in the order of `required`
    in [`valley-checks/v1`](#valley-checks). Each has:
    - `name` (`string`): The check's name.
    - `state` (`string`): `"passed"`, `"failed"`, `"pending"` or `"other"`.
    - `signer` (`string`, omitted when no signer counts): The signer of the note the check is judged
      by, as `<name>+<key hash>`.
    - `why` (`string`, omitted when passed): Why the check did not pass: attest's refusal, or why
      the note judged is not evidence for this check.
- **Where it comes from:** The required checks are derived as the host's check worker derives them:
  over the head's merge base with `main`, under both policy layers read at `main`'s tip on `origin`.
  Each check's note is chosen and read as approval reads it (`status/coverage.go`). Only the
  attestation refs `origin` holds for the head's tree count. The note judged is the first that
  verifies under the known-signers file the host publishes, by a signer who counts in this project.
  `VALLEY_KNOWN_SIGNERS` does not narrow it.
  - `passed`: the note judged is pure evidence from the `nix` runner, for this check's name and
    attribute, and records the check as passed.
  - `failed`: the note judged records the check as failed, or is the wrong kind, runner or
    attribute. `why` says which.
  - `pending`: no note about the check verifies and is signed by a signer who counts. When a note is
    there that does not count, `why` says why.
  - `other`: the check's runner is not `nix`. The host's check worker does not run it, so it does
    not count toward `state`.
- **Logs:** A check's logs stay in the worker's telemetry, read with
  `valley telemetry --json read --source worker --logs`.
- **Failures:** When the policy does not read, or `origin`'s evidence cannot be listed or fetched,
  the versions it was for carry no `checks`, and `stderr` says why.

##### Build times

Each nix check in `checks` also says how long the host's check worker took to build it for this
version, and how long the same check took for other recent changes. A client reads these to see when
a change makes its project's checks slower, before it is approved.

```json
"checks": {
  "state": "passed",
  "tree": "<valley-tree-v1 digest of the head's tree>",
  "build_ms": 550000,
  "eval_ms": 24000,
  "required": [
    {"name": "worker-e2e", "state": "passed", "signer": "<signer>+<key hash>", "build_ms": 431000, "cached": false, "baseline_ms": 331000, "grown": true},
    {"name": "cue-vet", "state": "passed", "signer": "<signer>+<key hash>", "build_ms": 70, "cached": true, "baseline_ms": 2100},
    {"name": "web-unit", "state": "pending", "new": true}
  ]
}
```

- **Fields:**
  - `build_ms` (`integer`, on `checks`): The sum of the build times of the checks built for this
    version. Checks build side by side, so the sum is more than the batch took.
  - `eval_ms` (`integer`, on `checks`): The sum of the evaluations of the attest runs that built
    them.
  - `build_ms` (`integer`, on a check): How long the newest `nix build` of the check for this
    version took.
  - `cached` (`boolean`): `true` when that build found the check's outputs already in the host's
    store, so it built nothing.
  - `baseline_ms` (`integer`): The check's baseline: the median `build_ms` of its newest 20 uncached
    builds that passed, in the same project and on the same capacity as this version's build. Builds
    of every version of this change are left out. When fewer than 20 are found, the baseline is the
    median of those.
  - `new` (`true`, otherwise omitted): No such build of the check was found, so it has no baseline.
  - `other_capacity` (`true`, otherwise omitted): With `new`: builds of the check exist, but only on
    other capacity, so the host was resized and the check starts afresh. It is not `grown`.
  - `grown` (`true`, otherwise omitted): This version's uncached build took longer than the baseline
    by more than both 20% of it and 30 seconds. Both thresholds are `grownShare` and `grownBy` in
    `status/checkcost.go`.
- **Where it comes from:** The numbers are the host's check worker's own measurements, never
  evidence. Each attest run the worker starts stores a `check.result` record for each check it
  builds in the worker's [telemetry](#valley-telemetry) stream, naming the project, change, version
  and tree. The listing reads the `worker` source as `valley telemetry read` does, over `ssh` to the
  checkout's telemetry remote, once for each host it lists. It reads the newest 1000 records, then
  older pages from a cursor, up to the newest 5000 records. A record whose producer did not record
  `cached` counts as cached when its build wrote no log, since building nothing writes none. A
  record with no `capacity` is compared only with other records with none.
- **Load:** Build times vary with the host's load. Batches build side by side and share the host's
  CPUs and memory, so the same check can take longer while other batches run. The thresholds of
  `grown` keep that noise from flagging every check.
- **Failures:** When the telemetry cannot be read, because the remote is not reached over `ssh`, the
  principal holds no `observe` grant, or the host serves no worker telemetry, these fields are left
  out. `stderr` says why once, and the check states are listed all the same.

##### Worker reports

`attest run` publishes nothing when any check of its batch fails, so a check the host's check worker
built and that failed has no note, and its `state` is `pending`. The worker's report, read from the
same telemetry as [build times](#build-times), tells it from a check not built yet. A client waiting
on a version reads it to learn of a failure without reading telemetry itself.

```json
"checks": {
  "state": "pending",
  "tree": "<valley-tree-v1 digest of the head's tree>",
  "required": [
    {"name": "valley-request", "state": "pending", "worker": {"result": "failed", "time": "2026-11-13T02:31:07.120Z", "run": "r20261113T022204-9f3a1c22"}},
    {"name": "web-unit", "state": "pending"}
  ]
}
```

- **Fields:**
  - `worker` (on a check, omitted otherwise): The worker's newest build of the check for this
    version's tree did not pass, and no note makes the check `passed`. The build may be for any
    change or version with the same tree. `result` is `failed`, or `error` when attest could not
    decide the check, as when it did not evaluate; `time` is when the build ended; `run` is the
    attest run whose records and logs say why.
  - `worker` (on `checks`, omitted otherwise): A check is `pending`, and the worker's newest batch
    for this tree failed before any check ran, as when its evaluation or attest itself failed. Its
    `result` is `failed`, `time` is when the batch ended, and `run` its attest run.
- **Not evidence:** A worker report is diagnostic. Nothing in it is signed, a check's `state` and
  `checks.state` come from notes alone, and neither approve nor the integrator reads it. When the
  telemetry cannot be read, no report is given.

#### `valley-plan/v1`

`valley plan --json` emits one indented `valley-plan/v1` JSON document.

```json
{
  "schema": "valley-plan/v1",
  "now": "2026-10-19T12:00:00Z",
  "operator": "operator",
  "projects": [
    {
      "project": "demo",
      "error": null,
      "tip": "6666666666666666666666666666666666666666",
      "roots": ["oc-c12d4ed"],
      "knots": [],
      "waiting_on_you": {
        "knots": ["oc-c12d4ed"],
        "changes": [],
        "changes_error": null
      },
      "in_flight": [],
      "open_residuals": []
    }
  ]
}
```

- **Fields:**
  - `schema`: `"valley-plan/v1"`.
  - `now` (`string`): UTC evaluation timestamp (`RFC 3339`).
  - `operator` (`string` or `null`): Principal from `--owner` or `git config valley.principal`.
  - `projects[]`: Each element has:
    - `project` (`string`), `error` (`string` or `null`), `tip` (`string`, commit OID of
      `refs/the-valley/knots` or `""` when the project has no graph).
    - `roots` (`array` of `string`): Root `outcome` knot IDs in tree order (`created`, `title`,
      `id`).
    - `knots` (`array` of `planKnot`): Every knot in tree walk order. Each `planKnot` embeds
      [`jsonKnot`](#valley-knot---json-valley-knotv1-valley-knotsv1-valley-knot-opv1-valley-knot-logv1-valley-knot-schemav1)
      (without `body` or `comments`, with `children` ordered in tree order and `progress` counted
      over all descendants) plus:
      - `state` (`string`): `"ready"`, `"in-progress"`, `"blocked"`, `"active"`, `"done"`, or
        `"abandoned"`.
      - `edges` (`array` of `planEdge`): Resolved cross-project references from `blocked_by` and
        `target`, each
        `{ "field": "blocked_by"|"target", "ref": "<project>:<id>", "project": <string>, "id": <string>, "state": "resolved"|"dangling", "why": "missing"|"unreadable"|null, "status": <string or null>, "title": <string or null> }`.
    - `waiting_on_you` (`object` or `null`):
      `{ "knots": [<id>...], "changes": [{ "repo", "handle", "change_id", "version", "title", "head" }...], "changes_error": <string or null> }`
      (`null` when `error != null`). `knots` is `null` when `operator` is `null`, and otherwise
      lists active `outcome`/`bug` and open `question` knots owned by `operator`.
    - `in_flight` (`array` of `string` or `null`): Claimed active knot IDs ordered by oldest
      `claimed_at` first.
    - `open_residuals` (`array` of `{ "parent": <id or null>, "bugs": [<id>...] }` or `null`): Open
      `bug` knots grouped by `parent`.

#### `valley knot --json` (`valley-knot/v1`, `valley-knots/v1`, `valley-knot-op/v1`, `valley-knot-log/v1`, `valley-knot-schema/v1`)

`valley knot <verb> --json` emits one of five indented JSON schemas depending on the subcommand:

```json
{
  "schema": "valley-knot-op/v1",
  "project": "demo",
  "op": "0123456789abcdef",
  "commit": "7777777777777777777777777777777777777777",
  "knot": {
    "id": "oc-c12d4ed",
    "type": "outcome",
    "status": "open",
    "active": true,
    "title": "Publish the CLI reference",
    "created": "2026-10-19",
    "created_by": "operator",
    "blocked_by": [],
    "changes": [],
    "path": "outcomes/oc-c12d4ed-publish-the-cli-reference.md",
    "body": "",
    "comment_count": 0,
    "ready": true,
    "waiting_on": [],
    "cleared_by_ending": [],
    "dangling": [],
    "unresolved": [],
    "children": [],
    "blocks": []
  }
}
```

- **Envelope by subcommand:**
  - `valley knot show <id> [--at <commit>] --json`:
    `{ "schema": "valley-knot/v1", "project": <string>, "tip": <oid>, "at": <oid>, "knot": <jsonKnot with body & comments> }`.
    `tip` is the current tip of `refs/the-valley/knots`. `at` is the full commit OID that `--at`
    resolved to, and is omitted when `--at` is not passed.
  - `valley knot log <id> --json`:
    `{ "schema": "valley-knot-log/v1", "project": <string>, "tip": <oid>, "id": <knot id>, "path": <knot file path>, "commits": [<logEntry>...] }`,
    newest first. Each `logEntry` is
    `{ "commit": <oid>, "at": <RFC 3339 UTC committer time>, "committer": <string>, "op": <16-hex-op-id>, "subject": <string>, "files": [{ "path": <string>, "change": "added"|"changed"|"deleted", "comment": <comment id> }...] }`,
    where `comment` is present only for files under `comments/<id>/`.
  - `valley knot list --json`:
    `{ "schema": "valley-knots/v1", "project": <string>, "tip": <oid>, "knots": [<jsonKnot without body & comments>...] }`.
  - `valley knot (new|set|link|unlink|edit|comment|claim|unclaim) --json`:
    `{ "schema": "valley-knot-op/v1", "project": <string>, "op": <16-hex-op-id>, "commit": <oid>, "knot": <jsonKnot with body & comments> }`.
    When a write subcommand is a no-op (for example, `set` or `claim` leaves the knot unchanged), it
    prints a note to `stderr`, pushes nothing, and emits no JSON on `stdout`.
  - `valley knot schema --json`:
    `{ "schema": "valley-knot-schema/v1", "ref": "refs/the-valley/knots", "types": [...], "fields": [...], "edges": [...], "limits": { "knots": 5000, "comments": 20000, "knot_bytes": 65536, "comment_bytes": 16384, "changed_paths_per_commit": 32, "title_bytes": 200, "list_items": 64 } }`.
- **`jsonKnot` fields:**
  - Stored fields: `id`, `type`, `status`, `active` (`bool`), `title`, `created`, `created_by`,
    `source` (`omitempty`), `parent` (`omitempty`), `owner` (`omitempty`), `blocked_by`
    (`[]string`), `claimed_by` (`omitempty`), `claimed_at` (`omitempty`), `changes` (`[]string`),
    `target` (`omitempty`), `graduated_into` (`omitempty`), `path`, `comment_count` (`int`).
  - Full-only fields (included in `show` and write ops, omitted in `list` and `plan`): `body`
    (`string`), `comments` (`array` of
    `{ "id" (<YYYYMMDDTHHMMSSZ>-<16-hex-op>), "author", "at" (RFC 3339), "op" (16-hex), "edited" (RFC 3339, omitempty), "edited_by" (omitempty), "body" }`,
    `omitempty` — omitted when the knot has `0` comments). `edited` and `edited_by` are included
    only on edited comments.
  - Derived `knot.View` fields: `ready` (`bool`), `waiting_on` (`[]string`), `cleared_by_ending`
    (`[]string`), `dangling` (`[]string`), `unresolved` (`[]string`), `children` (`[]string`),
    `blocks` (`[]string`), `progress` (`{ "done": <int>, "of": <int> }`, `omitempty`), `claim`
    (`{ "by": <string>, "at": <rfc3339>, "age_seconds": <int64>, "stale": <bool, true when age > 24h> }`,
    `omitempty`).

#### Telemetry answers (`valley-telemetry/v1`)

Every telemetry operation answers with JSON lines, one object each, told apart by `kind`
(`implemented`). `valley telemetry --json` prints them as they come.

```json
{"kind":"header","format":"valley-telemetry/v1","op":"read","host":"valley-host","server_time":"2026-11-01T17:20:04.112Z","limits":{"follow_seconds":60,"read_limit":200,"response_bytes":4194304},"collector":{"name":"valley-telemetry","exe":"/nix/store/…-valley-telemetry-0/bin/valley-telemetry","pid":4242}}
{"kind":"record","stream":"report.alice","seq":41,"type":"check.result","time":"2026-11-01T17:19:59.501Z","run":"r20261101T171940-9f3a1c22-checks","change":"kqxmrvtzkqxmrvtzkqxmrvtzkqxmrvtz","version":2,"head":"4ae651e56c34b79b324aca341508cf35c3aaae8e","tree":"9c1f…","check":"fast","data":{"result":"passed","build_ms":130,"slot_wait_ms":0,"eval_ms":2210,"check_ms":2340,"build_began":"2026-11-01T17:19:59.371Z","build_ended":"2026-11-01T17:19:59.501Z","log_bytes":5,"cached":false,"elapsed_ms":2400},"producer":{"name":"attest","exe":"/nix/store/…-valley-attest-unwrapped-0/bin/attest","pid":3121},"principal":"alice","received":"2026-11-01T17:20:01.006Z","client_id":"0123456789abcdef:41"}
{"kind":"end","cursor":"report.alice=fedcba9876543210:41,worker=0123456789abcdef:212","truncated":false,"bytes":1873}
```

The kinds:

- `header`: the first line. The host's name and clock, the format, the limits the collector held the
  request to, and the collector's own executable.
- `source`: one source. `name`, `description`, `location` (`local`, `remote` or `client`),
  `enabled`, and `state` with `detail` saying why. `state` is `disabled` (not enabled in the host's
  configuration), `unavailable` (not observable: a unit that is not loaded, a stream that cannot be
  read, a remote source that never reported), `failed` (a unit failed, or its last run did not
  succeed), `stale` (a run recorded a start and no end while none of the source's units runs, or a
  remote source stopped reporting), `active` or `idle`. `unit_states` holds each unit's properties
  from a fixed list: load, active and sub state, result, main process exit code and status, start
  and exit times, restarts, memory, CPU time, invocation and, for a timer, its last and next
  trigger. `stream` gives the producer stream's epoch, first and last numbers and newest record.
  `journal_since` is the time of the oldest journal entry the host still holds for the units: the
  host's journal settings decide that horizon, not the collector. `configured` names the store paths
  the host was configured with, which are not proof of what runs; a record's `producer` says what
  ran. `instruments` and `not_instrumented` say what the source records. With `snapshot`, also
  `exported_state`, `open_runs` and `latest_runs`.
- `record`: one stored record (below).
- `gap`: records a reader asked for and will not get. `reason` is `retention`, with the numbers
  lost, `reset`, or `ahead`.
- `lifecycle`: an entry systemd itself wrote to the journal about a unit.
- `log`: output, only with `--logs`, marked `"untrusted": true`, every control character escaped.
- `heartbeat`: in a `follow`, every 10 seconds, with the cursor so far.
- `unavailable`: a part of the answer that could not be read, and why.
- `ack`: the answer to a `report`: how many records were accepted, already held, or refused, the
  first problems, and the highest number held for each sender epoch.
- `error`: the request was refused or failed. Nothing before it is complete.
- `end`: the last line of an answer that ended as it should, with the cursor to resume from, and
  `truncated` when the answer stopped at its size bound.

A record has a `type`, the producer's own `time`, and what it is about: `run`, `project`, `change`,
`version`, `head`, `tree` and `check`, where known. `data` holds the rest, and every record's
`elapsed_ms` is the time since its run began on the producer's own clock. A reported record also
carries the `principal` the host derived from the sender's key, the host's `received` time, and the
sender's own `client_id`. Two machines' times are never subtracted: their clocks can differ, and a
workstation can sleep. Within one run, `elapsed_ms` and `build_began` and `build_ended` order what
happened.

The types:

| Producer              | Types                                                                                                                                                                                              |
| :-------------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| check worker          | `pass.start`, `pass.end`, `pass.interrupted` (inferred, at the next pass), `change.seen`, `batch.start`, `batch.end`, `capacity`, `backoff`, `publish.start`, `publish.end`                        |
| `attest run`          | `run.start`, `run.end`, `eval.start`, `eval.end`, `check.queued`, `check.build-start`, `check.build-end`, `check.start`, `check.result`, `evidence.stored`                                         |
| any `valley` command  | `command`: the verb, flag names, project, exit status, wall time and each phase's time and processes                                                                                               |
| `valley approve`      | `approve.start`, `approve.policy`, `approve.coverage`, `approve.checks`, `approve.request`, `approve.end`                                                                                          |
| a workstation's flush | `check.output`, a piece of a check's output, shown only with `--logs`                                                                                                                              |
| integrator            | `decision`: the request, outcome, total duration and stage durations; for a decision made in a pass, also the deciding process and pass and when that process first listed the request at its head |
| collector             | `report.gap`: a sender's records that never arrived                                                                                                                                                |

A check's records come as its work happens, not in the order the checks were given: a fast check's
`check.result` is stored while a slow one still builds. `slot_wait_ms` is how long a build waited
for a build slot, `build_ms` how long its `nix build` ran, `eval_ms` the shared evaluation plus the
check's own, and `check_ms` all three with the store probe. `cached` is `true` when the build
neither built nor fetched anything, because the check's outputs were already in the store.

`check.build-end` and a built check's `check.result` carry `drv` (`implemented`,
`attest/progress.go`), the store path of the derivation whose build decided the check; checks that
share a derivation name the same one. A check whose dependency failed to build still names its own
derivation, which Nix never built and has no log for; Nix's error in the check's log (`--logs`)
names the dependency that failed. A `check.result` decided by evaluation carries `error` and no
`drv`, and an effectful check's result names no `drv`. `build_error` says how a check's `nix build`
ended when it failed; a build that ended before its builder started leaves Nix no log, and
`build_error` is then the diagnosis. With the builder's Nix setting `keep-build-log` on, as it is by
default, Nix keeps the full build log of every derivation it builds, failed builds included, on the
builder until the log is deleted. That setting, and whether a client can read the builder's store or
a binary cache of it that serves build logs, are deployment choices: `nix log <drv>` reads the log
on the builder or on such a client. The valley does not manage that log's retention; telemetry keeps
its own bounded copy of the build output in the check's log (`--logs`).

`capacity` is what the worker built on, as it gave it to attest (`--capacity`):
`slots=2 batches=2 max_jobs=2 cores=2 cpus=6`, which is the worker's `--slots` (or one per CPU), its
`--batches`, nix's `max-jobs` and `cores`, and the CPU count. A run given `--eval-reservations`
waits to be admitted before it evaluates. `eval.start` comes once it is admitted, and carries the
estimate and the budget as `eval_estimate_bytes` and `eval_budget_bytes`. `eval.end` gives the
evaluation's own time as `eval_ms`, the wait apart as `eval_wait_ms`, and the evaluation's peak
memory as `eval_max_rss_bytes`: the largest maximum resident set size of the `nix` evaluations the
run made. `eval_outcome` says how they ended: `ok`, `failed` or `killed`, as `--eval-peak` writes
it. No `eval_ms` counts the wait. Checks build side by side, so their `check_ms` do not add up to a
run's wall time.

The check worker's `batch.start` carries the batch's evaluation estimate and the evaluation budget
as `eval_estimate_bytes` and `eval_budget_bytes`. Its `batch.end` carries `result`: `passed`,
`failed`, or `cancelled` for a batch the pass stopped, with `reason` for the last two. Its
`batch.start`, `batch.end`, `publish.start` and `publish.end`, and each attempt in its `state.json`,
carry `class`: `ready` for a ready change's active version, `follow` for a follow run on `main`'s
tip, or `request` for a check request. A follow run and a request carry no `change`, so
`valley pending` tells a running follow run by its class. A `check.result` names no class:
`valley pending` counts one toward `main`'s state when its tree is one its walk read on `main`,
whichever batch built it. A record that carries no class comes from a worker that ran no request: it
is a ready change's when it carries a `change`, and a follow run's otherwise. A check request that
will not be built again until its ref moves or goes gets one `backoff` with `class` `request`, its
`ref` and `reason`, and no `retry`. A `capacity` record says a batch's estimate is larger than the
whole budget, so its evaluation runs alone. It carries the same two fields and `budget_from`, where
the budget came from.

A `decision` record carries the timing information of the integrator's timing line
([architecture](./architecture.md#the-integrator)) in its `data`: `request`, `target`, `tip`,
`outcome`, `duration_ms`, `began` (when judging began, the timing line's `time`), and
`stage_<name>_ms` for each stage the decision reached. `project`, `change` and `head` are top-level
record fields. A decision made in a pass also carries what happened before it began.

A sighting is the process listing a request ref at its head. The process resets the sighting when a
listing finds a different head, and forgets it when a successful listing omits the request. A
request listed after it was forgotten gets a new first sighting.

- `process`: this start of the integrator, given a fresh name at every start.
- `pass` and `pass_reason`: which pass decided the request and why that pass started. `pass` is
  counted from 1 in its process. `pass_reason` is `startup`, `due`, `timer`, `follow-up`, `watcher`,
  or `reconcile` for a pass run by hand.
- `pass_listed`: when that pass listed the requests.
- `first_seen` and `first_seen_pass`: when the process first listed the request at its head, and in
  which pass.
- `first_seen_at_start`: true when the remembered first sighting of this request at this head was in
  the process's first pass. The request may already have been waiting before the process started.
- `seen_to_began_ms` and `listed_to_began_ms`: how long the request waited before judging began.
  `seen_to_began_ms` measures from `first_seen` to `began`, and `listed_to_began_ms` measures from
  `pass_listed` to `began`.

For one landing, a reader has `first_seen`, then `began`, then `began` plus `duration_ms`. These
times come from the integrator's own clock. When workstation telemetry is enabled and its records
are retained, the `approve.*` records in the table above describe the approval attempt using the
workstation's clock. The integrator records neither the approval time nor the time the host accepted
the request ref. Host acceptance time is not instrumented.

### Web export (`the-valley/web-export/v2`)

A web export is the snapshot of exported projects that a valley host sends to a read-only web
server. It includes every project that at least one reader may read at that server, and one shared
export serves all of the server's readers. It consists of `export.json`, one git bundle of `main`
for each exported project, and a signed manifest that authenticates both. A separate signed
document, the [authorization](#web-authorization-the-valleyweb-authorizationv1), states who may read
which project. The export carries no reader and no visibility, so a content upload never grants or
restores access. A publisher on the valley host pushes both over HTTP to a receiver on the web
server, and the web server never connects back to the host. Package `export` of the `web` module
([`web/export/`](../web/export/)) implements the types, the verification checks below, and the
receiver's store. `valley-web-publish` is the publisher,
[`valley-web-receive`](#web-export-receiver-valley-web-receive) is the receiver, and the web server,
[`valley-web`](#web-server-valley-web), reads the receiver's store with the package.

#### `export.json` (`valley-web-export/v2`)

`export.Build` builds `export.json` from the valley CLI's JSON output and the publisher's
configuration. It reads `valley plan --all --json`, `valley pending --all --json`, and
`valley knot show --project <project> <id> --json` for every knot in every exported project. The
publisher also gives it each exported project's publication identity, each exported project's `main`
commit (`source_tip`), and a display mapping for principal names. `Export.Encode` writes the export
as compact JSON ending with a newline.

```json
{
  "schema": "valley-web-export/v2",
  "collected": "2026-10-25T12:00:00Z",
  "groups": [{ "group": "core", "name": "tools", "aliases": ["t"] }],
  "projects": [
    {
      "project": "app",
      "identity": "9da6809f038df92138c131cd16bed76d",
      "group": "core",
      "aliases": ["app"],
      "graph_tip": "3f6a0c1d9e8b7a6f5e4d3c2b1a0f9e8d7c6b5a49",
      "source_tip": "ff4ea8a16ee7db8ebda8169da1ce9d6cc2a2ede1",
      "roots": ["oc-a000001"],
      "knots": [],
      "in_flight": [],
      "open_residuals": [],
      "changes": []
    }
  ]
}
```

- **What is exported:** `export.Build` exports the projects its `Identities` map names, each with
  the publication identity given. The publisher names a project when both consents authorize some
  reader, `anyone` or a named principal, to read it at the destination (see
  [Read policy](#read-policy-schemareadcue)) and the host declaration places it in a group. Every
  knot and every comment of an exported project is included. The authorization alone decides whether
  a server shows the project.
- **Top-level fields:** `schema` (`"valley-web-export/v2"`), `collected` (`string`, the plan's
  `now`), `groups`, and `projects` (sorted by project name).
- **`groups[]` fields:** The groups of the exported projects, sorted by identifier. Only groups with
  at least one exported project are included. `groups` is omitted when empty.
  - `group` (`string`): The group's identifier, which follows the project-name pattern. No URL shows
    it.
  - `name` (`string`): The group's web name, used as the first URL segment for its projects.
  - `aliases` (`array` of `string`, omitted when empty): Additional first-segment names that
    redirect to the same path under `name`.
- **`projects[]` fields:**
  - `project` (`string`): The project's identifier (`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`, at most 64
    bytes). The pattern forbids `/` and dot segments (`.` and `..`), so the name is safe to use as a
    file name.
  - `identity` (`string`): The project's publication identity, 32 lowercase hex digits, as its
    `policy/read` declares it. An authorization names the project by this identity and its name.
  - `group` (`string`, omitted when empty): The identifier of the project's group. A project without
    a `group` has no URL, and `valley-web` treats it as absent from the export.
  - `name` (`string`, omitted when empty): The project's web name, used as the second segment of its
    URLs. It is unique within its group and may differ from `project`. Every project with a `group`
    has a `name`.
  - `former_names` (`array` of `string`, omitted when empty): The project's former web names within
    its group, which redirect to the same path under `/<group name>/<name>`.
  - `aliases` (`array` of `string`, omitted when empty): The project's short aliases, used as first
    URL segments that redirect to the same path under `/<group name>/<name>`.
  - `graph_tip` (`string`): Commit object ID of `refs/the-valley/knots` where the knots were read,
    or `""` when the project has no plan graph.
  - `source_tip` (`string`): Commit object ID of `refs/heads/main` carried by the project's bundle.
  - `roots` and `open_residuals`: Same as in [`valley-plan/v1`](#valley-planv1).
  - `knots` (`array`): Every knot in the project, in tree order. Each item carries the `planKnot`
    fields of `valley-plan/v1` plus `body` and `comments` from the knot's detail JSON. It omits
    `path`, `claimed_by`, and `claimed_at`; claim details live in the `claim` object. Each comment
    carries `author`, `at`, `op`, and `body`. An edited comment also carries `edited` (when it was
    last edited) and `edited_by` (who edited it); a comment never edited has neither field.
  - `in_flight` (`array` of `string`): Active claimed knots ordered from oldest claim to newest,
    followed in tree order by active unclaimed knots whose status is `in-progress`.
  - `changes` (`array`): Ready changes that have not landed as any version. Each item carries
    `change_id`, `handle`, `target`, `owner`, `includes`, `knots`, and the active version alone as
    `version`:
    `{ "n", "head", "title", "uploader", "landing", "request": { "commit" } or null, "outcome": { "decision", "head", "tip" } or null }`.
    `includes` lists only changes that are also in `changes`.
- **What is left out:** `export.Build` reads only the fields it knows, so any field added to the
  CLI's JSON is ignored until the projection names it. From the plan, it omits `operator`,
  `waiting_on_you`, and each project's `error`. From the pending listing, it omits `host` and each
  repository's `url`, `error`, `drafts`, and `branches`. From each change, it omits `record`, `seq`,
  `state`, `restack`, and every version except the active one; from the active version, it omits
  `branch`, `landed_commit`, and `request.ref`. From each knot, it omits `path`, `claimed_by`, and
  `claimed_at`. From each comment, it omits `id`.
- **Principal names:** The display mapping (`export.Principals`) rewrites `created_by`, `owner`,
  `claim.by`, each comment's `author` and `edited_by`, a change's `owner`, and a version's
  `uploader` to configured display names such as `operator` or `agent`. Each display name is 1 to 64
  bytes of UTF-8 with no control characters. An empty field stays empty, and any unmapped name
  becomes `contributor`. Free-text fields (`title`, `body`, comment bodies, and `source`) are
  exported as written.
- **References to hidden projects:** When a knot's `blocked_by` or `target` refers to a project that
  is not exported, the knot's `blocked_by` and `target` fields keep the `"<project>:<id>"` string as
  written. The corresponding entry in `edges` has `"state": "hidden"` and `null` for `why`,
  `status`, and `title`. The reference is removed from `waiting_on`, `cleared_by_ending`,
  `dangling`, and `unresolved`, because those lists reflect the hidden knot's status. The referring
  knot's `state` and `ready` are unchanged, so a blocker in a hidden project still blocks it. When
  the export removes at least one reference from the knot's `waiting_on`, the knot carries
  `"waiting_on_hidden": true`. `waiting_on` lists each reference that remains a blocker: one that
  names an open knot, a missing knot, or a knot in a graph that could not be read. The field omits
  the hidden knots' IDs and count. Other knots omit `waiting_on_hidden`, and `export.Decode` accepts
  exports without it (see [Unpublished blockers](./architecture.md#unpublished-blockers) for what a
  reader can infer when `blocked_by` names a single hidden knot).
- **Refusals (`export.Build`):** `export.Build` fails rather than build a partial export. It fails
  when an exported project is missing or has an `error` in the plan or the pending listing, or when
  a knot in an exported project is missing its detail, appears twice, or has no `body`. It fails
  with `export.ErrInconsistent` when a knot's detail was read at a different graph `tip` than the
  plan or its comment count disagrees with `comment_count`. On `ErrInconsistent`, the publisher
  reads its inputs again. It also fails when an exported project has no group, or when the groups
  and placements fail `export.CheckNames`.
- **Strict reading (`export.Decode`):** `export.Decode` rejects unknown JSON fields and any
  non-whitespace token after the root JSON object. It decodes with `exactjson`: every key must match
  its field name in exact case (without ASCII or Unicode case folding), and duplicate keys in one
  object are refused. An array or object for a scalar field is refused before its contents are read,
  and arrays or objects nested more than 1000 levels deep (`exactjson.MaxDepth`) are refused. It
  requires `schema` to be `"valley-web-export/v2"`, projects to appear once in ascending name order
  with valid project names and an `identity` of 32 lowercase hex digits, and knot IDs to be valid
  and unique within each project. Groups must appear once in ascending identifier order, and every
  group must be referenced by at least one project. Every group a project names must appear in
  `groups`. A project with a `group` must have a web `name`, and a project with `name`,
  `former_names`, or `aliases` must have a `group`. Every group identifier, group name, web name,
  former name, and alias must follow the project-name rule. Group names, group aliases, and project
  aliases must be distinct from one another and from `-`, ignoring ASCII case. Within each group,
  project web names and former names must be distinct from one another, ignoring ASCII case. An
  export without `groups` is valid when no project names a group. Each project's `source_tip`,
  non-empty `graph_tip`, and each change's `version.head` must be a 40- or 64-hex lowercase object
  ID. Every knot's `title`, `body`, `source`, `created_by`, and `owner`, and every comment's `body`,
  `author`, `edited`, and `edited_by`, must be valid UTF-8 with no control characters other than
  `\n` and `\t`.
- **Content digest (`Export.Digest`):** `Export.Digest` is the 64-hex SHA-256 of the export's JSON
  with `collected` cleared and each claim's `age_seconds` and `stale` zeroed. Those fields change
  with the clock rather than with the valley, so two exports of the same valley state have the same
  digest. A reader computes a claim's age from `claim.at`.

#### Web export manifest

The manifest is a [signed note](#signed-notes-and-attestation-statement-the-valleyattestationv1)
signed by the publisher's export key:

```text
the-valley/web-export/v2
instance valley-host
destination example.org
sequence 1792929630000000000
file export.json 2a841dd0581200e7ecc0443fe0a39ab502cd884c09f9232bc372ca108a0e2a99 5108
project app 9da6809f038df92138c131cd16bed76d 3f6a0c1d9e8b7a6f5e4d3c2b1a0f9e8d7c6b5a49 ff4ea8a16ee7db8ebda8169da1ce9d6cc2a2ede1
bundle app fffb1ae32f18c72dae5ee91ed0bcd14f5462cc10900db4d1cf7abc480975443b 1133

— valley-host/web-export e7kLV5lThaGSbsBUVC2cJ8I1vn6XJWS9+L0wwWmdRAYL827G/au5kE5OidGXMH+ofpnTprs+o4GgPNuTwqOexf8zrgw=
```

- **Records:** Line 1 is `the-valley/web-export/v2`. Each remaining line in the note body is a
  keyword and its fields, separated by single spaces:
  - `instance <name>`: Name of the valley instance that signed the manifest.
  - `destination <name>`: Name of the target receiver, matching the receiver's configuration.
  - `sequence <decimal>`: Signing time in Unix nanoseconds. There is no separate sequence counter.
  - `file export.json <sha256> <size>`: SHA-256 digest and byte size of `export.json`.
  - `project <name> <identity> <graph-tip> <source-tip>` and `bundle <name> <sha256> <size>`: One
    pair for each exported project. `<identity>` is the project's publication identity, 32 lowercase
    hex digits. A project with no plan graph writes `-` for `<graph-tip>`. No record names a reader.
- **Grammar rules (`export.ParseManifest`, `Manifest.Text`):** `instance`, `destination`,
  `sequence`, and `file` appear once each. Each exported project has one `project` record and one
  `bundle` record; no project may appear twice, and no `bundle` record may name a project without a
  `project` record. Names in `instance`, `destination`, `project`, and `bundle` follow the
  project-name rule (`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`, at most 64 bytes). Tips (other than `-`) are
  40- or 64-hex lowercase object IDs. Hashes are 64 lowercase hex digits. Sizes and `sequence` are
  positive 64-bit decimal integers with no sign and no leading zero. If two declared bodies share a
  hash, they must declare the same size. `ParseManifest` accepts records in any order;
  `Manifest.Text` writes them in the order shown above, with projects sorted by name.
- **Admission (`export.VerifyManifest`):** The receiver verifies a manifest in six separate steps,
  in this exact order:
  1. Read the manifest. The receiver reads up to 65,537 bytes so that it can tell when the manifest
     is too long. It accepts at most 64 KiB (`MaxManifest = 65,536` bytes) and refuses a longer one
     as `too-large`.
  2. Open the signed note under the receiver's pinned verifier keys.
  3. Check the `the-valley/web-export/v2` header line and parse the records.
  4. Require `instance` and `destination` to match the receiver's configured instance and
     destination.
  5. Require `sequence` to be strictly greater than the receiver's `high-water` mark.
  6. Require the signing time (`sequence`) to be at most 72 hours (`MaxAge`) behind and at most 1
     minute (`MaxAhead`) ahead of the receiver's clock.

  The signing-time window bounds how old a manifest can be replayed if the receiver loses its
  `high-water` file. It never expires an export after the receiver has accepted it.

- **Agreement (`Manifest.CheckExport`):** `Manifest.CheckExport` checks that `export.json` has the
  SHA-256 and byte size declared in the `file` record, passes `export.Decode`, and lists the same
  projects as the manifest with the same `identity`, `graph_tip`, and `source_tip`.

#### Web authorization (`the-valley/web-authorization/v1`)

An authorization is a signed note that states who may read which project at one destination. The
publisher's policy path is its only writer, and it signs with the same export key as content
manifests. The receiver stores the newest authorization it admits. `valley-web` serves a project
only while the stored authorization names that project by name and identity and grants access to the
request's reader (`implemented`).

```text
the-valley/web-authorization/v1
instance valley-host
destination example.org
sequence 42
checked 2026-10-29T01:03:00Z
basis 41
project app 9da6809f038df92138c131cd16bed76d
reader app anyone
binding lk-0123456789abcdef alice 3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7

— valley-host/web-export e7kLV5lThaGSbsBUVC2cJ8I1vn6XJWS9+L0wwWmdRAYL827G/au5kE5OidGXMH+ofpnTprs+o4GgPNuTwqOexf8zrgw=
```

- **Records:** Line 1 is `the-valley/web-authorization/v1`. Each remaining line in the note body is
  a keyword and its fields, separated by single spaces:
  - `instance <name>` and `destination <name>`: As in the manifest.
  - `sequence <decimal>`: The publisher's authorization counter. It uses no clock. Each
    authorization the publisher signs carries a greater sequence than every earlier one.
  - `checked <time>`: When the publisher last finished a complete policy check, in RFC 3339 UTC to
    the second. Pages display this time. Access never depends on it.
  - `basis <decimal>` (optional): The sequence of the authorization the receiver must hold for this
    one to be stored. The publisher writes it only when a project keeps access that an incomplete
    policy check could not confirm, and the basis is the authorization the receiver last
    acknowledged. It is less than `sequence`.
  - `project <name> <identity>`: One project the authorization names, with its publication identity.
  - `reader <name> <principal>`: One effective reader of the project `<name>`. Every named project
    has at least one reader. The publisher writes one line for each effective reader, `anyone` or a
    named principal, of each project that the host declaration places in a group.
  - `binding <id> <principal> <verifier>`: One active read link (see
    [Web read links](#web-read-links)). `<id>` is the credential ID, `lk-` and 16 lowercase hex
    digits. `<principal>` is the registry principal the link identifies, never `anyone`.
    `<verifier>` is the lowercase hex SHA-256 of the link's 32 secret bytes. A credential with no
    binding is revoked. `valley-web` redeems a link only while an authorization binds it, and keeps
    a session valid only while the stored binding matches the principal and verifier the link was
    redeemed under (see [Reader sessions](#reader-sessions)).
- **Grammar rules (`export.ParseAuthorization`, `Authorization.Text`):** `instance`, `destination`,
  `sequence`, and `checked` appear once each, and `basis` at most once. Each project appears once,
  each reader of a project appears once, and every `reader` record names a project that has a
  `project` record. Names and principals follow the project-name rule. `ParseAuthorization` accepts
  records in any order; `Authorization.Text` writes them in the order shown above, with projects
  sorted by name and readers sorted, and bindings after them sorted by ID. Each credential ID
  appears in at most one binding, and an authorization carries at most 1,000 bindings
  (`export.MaxBindings`).
- **Size limit (`export.MaxAuthorization`):** A signed authorization is at most 256 KiB, the most a
  receiver reads. `Authorization.Sign` refuses a larger one as `too-large` before it signs. A pass
  signs the full authorization only when its signed size is at most 256 KiB minus 64 bytes
  (`export.FallbackRoom`). Those 64 bytes reserve room for a longer `sequence` and an added `basis`
  in a later fallback. Otherwise the pass builds a bounded fallback (`export.Narrow`) from the last
  authorization the receiver acknowledged, keeping only the projects, readers, and bindings that
  both the acknowledged authorization and the current check allow, with the current check's
  `instance`, `destination`, `sequence`, `checked`, and `basis`. Because the acknowledged
  authorization may have been signed without that 64-byte reserve, the fallback can itself exceed
  256 KiB. The pass measures the fallback and, if it exceeds 256 KiB, restricts it further
  (`export.Fit`) one step at a time, signing the first result that fits:
  1. Drop whole projects kept only on the `basis`, one at a time in name order. Once no project kept
     on the `basis` remains, drop the `basis` record too.
  2. Drop one reader at a time from the project with the most remaining readers (breaking ties by
     the earliest project name), removing the reader whose name sorts last. Dropping a project's
     last reader drops its `project` record as well.
  3. Drop one `binding` record at a time, in credential ID order.

  After the last step, the authorization grants nothing: it has no `project`, `reader`, `binding`,
  or `basis` record. It always fits.

- **Admission (`export.VerifyAuthorization`):** The receiver admits an authorization in six separate
  steps, in this exact order:
  1. Read at most 256 KiB (`MaxAuthorization`), and refuse a longer one as `too-large`.
  2. Open the signed note under the receiver's pinned verifier keys.
  3. Check the `the-valley/web-authorization/v1` header line and parse the records. A content
     manifest fails here as `bad-manifest`, as does an authorization posted as a manifest.
  4. Require `instance` and `destination` to match the receiver's configuration.
  5. Require `sequence` to be strictly greater than the stored authorization's sequence.
  6. Require `basis`, when present, to equal the stored authorization's sequence. Otherwise refuse
     it as `stale-basis`, with the stored sequence as `high_water`.

  Admission checks no age window. An authorization above the stored sequence is admitted regardless
  of how old its `checked` time is or how far the clocks disagree. If the stored authorization
  cannot be read, step 5 fails with an error rather than treating the stored sequence as 0, so no
  replay is admitted over it.

- **Storing (`Store.Authorize`):** The receiver takes `authorization.lock`, checks the sequence and
  the basis again, and writes the signed note to `<payload>/authorization` durably: it syncs a
  temporary file, renames it over the old one while it holds `<payload>/serving.lock` exclusively,
  releases that lock, and syncs the directory. It takes no activation lock, reads no graph, checks
  no repository, and runs no sweep, so a stalled upload or commit never holds it up. The receiver
  replies once the note is on disk and `serving.lock` is released.

| Request                                                  | Reply                                                                                                                                                                                                                                                                                                      |
| :------------------------------------------------------- | :--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /web-export/v2/authorization` with the signed note | `200` and `valley-web-authorized/v1`: the `sequence` stored, `active` (the served export's `sequence` and content `digest`, or `null`), and `missing` (projects of the active export the authorization names whose repositories the receiver deleted when an earlier authorization withdrew them, or `[]`) |

- **Withdrawal:** A project omitted from the stored authorization is hidden starting with the next
  request. The publisher omits a project once it has no effective reader left. After replying, the
  receiver deletes the project's repository from the active generation once no reader holds the
  generation (`Store.Prune`). It retries with a backoff that doubles up to five seconds for up to
  five minutes, and logs any prune it could not finish. The next authorization, activation, or
  receiver start tries again. `export.json` keeps its signed bytes, so it still holds the withdrawn
  project's plan text until a later activation replaces the generation and deletes the old one. A
  prune selects the withdrawn repositories, then takes `authorization.lock`, reads the authorization
  again, and renames away only the repositories it still does not name. So a repository that an
  authorization names again is never deleted after the receiver replies to that authorization. If a
  prune deleted it first, the reply lists the project in `missing`, and the next content upload
  sends its bundle again.
- **Refusals:** Uses the same refusal format and codes as the upload. `replayed` and `stale-basis`
  carry the stored sequence as `high_water`.

#### Web read links

A read link is a bearer credential for reading at the edge. It identifies one registry principal,
and it authorizes what that principal may read there and nothing more (`implemented`). The edge
redeems each read link once and starts a browser session (see [Reader sessions](#reader-sessions)).

```text
valley-web-link issue --principal alice --note laptop
valley-web-link list
valley-web-link revoke lk-0123456789abcdef
valley-web-link revoke --principal alice
valley-web-link revoke --all
valley-web-link prune
```

- **The wrapper (`valley-web-link`, `deployment choice`):** The web publisher module installs it,
  and the operator runs it as root. It runs `valley-web-publish link` with the module's paths, sets
  `ulimit -c 0`, and gives git the unit's exact `safe.directory` entries, because root owns no
  repository. After every `issue` or `revoke`, whether or not it changed anything, it starts
  `valley-web-publish-policy.service`, a oneshot that runs the publisher's pass with `--policy-only`
  in the same sandbox as `valley-web-publish.service`. It then runs `link list --check` over every
  credential. A policy pass that was already running when the command started may have signed before
  the change, and `systemctl start` returns when that pass ends. So while a credential is still
  `pending`, the wrapper starts the policy pass and runs the check once more, without repeating the
  change. It prints each credential still `pending`, and exits 1 while any is. Running a `revoke`
  again therefore retries its delivery. The wrapper runs `list` and `prune` alone, as root, and
  starts no pass.
- **`valley-web-publish link issue --principal NAME [--note TEXT]`:** Reads the registry and the
  projects' `policy/read` the way a policy pass does, into a temporary cache it removes. It refuses
  unless the principal may read at least one project at `--destination` that the host declaration
  places in a group. It also refuses when the file it would write is larger than 1 MiB less 64 KiB
  (`linksHeadroom`), with a message to run `prune`. It then makes its process non-dumpable
  (`prctl(PR_SET_DUMPABLE, 0)`), generates the secret, adds a credential to the file, and prints the
  link once on stdout. The note is at most 100 characters, with no control characters.
- **`valley-web-publish link list [--check] [ID...]`:** Shows each credential's ID, principal, state
  (`active` or `revoked`), delivery, issue time and note. It reads the publisher's state and never
  contacts the edge, and it does not know whether a link was redeemed. Delivery is one of:
  - `enforced`: the receiver acknowledged an authorization that carried the links of the revision
    that set the credential's state, or of a later revision.
  - `pending`: the receiver has acknowledged no such authorization, or the publisher has no delivery
    record. When a pass sends a bounded fallback, the delivery record records the credential-file
    revision from the acknowledged authorization that the fallback narrowed. Any link issued or
    revoked in a later revision therefore stays `pending` in `link list`, even though the fallback
    delivers the revocation. A fallback that drops a binding to fit within the size limit is
    recorded as carrying no links from the credential file, so every credential stays `pending`
    until an authorization fits.

  With `--check`, it exits 1 when a credential it shows is `pending`.

- **`valley-web-publish link revoke (ID | --principal NAME | --all)`:** Records a revocation time on
  each matching active credential. A revocation is permanent. It does not change the registry. It
  writes the file only when it revoked a credential. A revoke is never refused for the file's size:
  the 64 KiB `issue` leaves free fits a revocation of all 1,000 active credentials, each adding at
  most 59 bytes.
- **`valley-web-publish link prune`:** Removes each revoked credential whose revocation is
  `enforced`, and keeps each one still `pending`. It writes the file at the next revision when it
  removes any. Removing a record loses nothing: the edge accepts only a credential the stored
  authorization binds, so an absent credential is as revoked as a revoked one. Each ID has 64 random
  bits, and `issue` never issues an ID that the file already holds.
- **Flags:** `--links FILE` (required) is the credential file. It may not be named `lock`.
  `--state DIR` is the publisher's state directory, whose delivery record every verb reads.
  `--instance-repo`, `--destination` and `--host` are required for `issue`, and `issue` alone
  accepts them, `--registry-ref`, `--registry-dir` and the schemas.
- **The link:** `https://<destination>/-/redeem#<id>.<secret>`. `<destination>` is the publisher's
  `--destination`. `<secret>` is 32 random bytes from `crypto/rand`, in base64url without padding,
  43 characters. The part after `#` stays in the browser and is not sent in the request line.
- **The credential file (`--links`):** JSON, read strictly: unknown or misspelled keys, repeated
  keys, a repeated ID, a malformed field, or more than 1,000 active credentials fail it. A missing
  or empty file holds no credentials. Reads and writes hold it to 1 MiB (`maxLinksFile`). Every
  change takes the links lock, then reads the file, writes a temporary file, syncs it, and renames
  it over the file. The file has mode 0640, in the group of its directory. The module keeps it at
  `/var/lib/valley-web-links/links`, owned by root and the group `valley-web-links`, in a directory
  of mode 0750 with the same owners (`deployment choice`). Because the edge also holds the
  verifiers, the verifiers are not secret; the file needs integrity, and only root can write it.

  ```json
  {
    "revision": 4,
    "links": [
      {
        "id": "lk-0123456789abcdef",
        "principal": "alice",
        "note": "laptop",
        "verifier": "3a6eb0790f39ac87c94f3856b2dd2c5d110e6811602261a9a923d3bb23adc8b7",
        "issued": "2026-10-29T12:00:00Z",
        "revoked": "2026-10-30T08:00:00Z",
        "changed": 4
      }
    ]
  }
  ```

  `verifier` is the lowercase hex SHA-256 of the 32 secret bytes. A 256-bit random secret needs no
  slow hash. `revoked` is absent while the credential is active. `changed` is the file's revision
  that set the credential's current state: the revision its issue wrote, or its revocation. The file
  never holds a secret.

- **The links lock (`lock` beside `FILE`):** An exclusive `flock` on the file named `lock` in the
  credential file's directory. A change (`issue`, `revoke`, `prune`) holds it alone, and takes no
  lock in `--state`. A pass takes it inside the authorization lock, just before it reads the file,
  and holds it until it has signed. Each waits at most 60 seconds for it and says on stderr that it
  is waiting. If the wait runs out, a change fails without writing, whereas a pass signs and sends
  an authorization with no bindings and then fails. The lock is opened with `O_NOFOLLOW` and
  `O_NONBLOCK`, so a symbolic link or a FIFO there is refused without following or blocking.
  Anything but a regular file owned by root, or by the user who runs the command, is refused. A
  missing lock is made, mode 0640. The module's tmpfiles makes it, owned by root and the group
  `valley-web-links`, mode 0640, so the publisher can open and lock it but can make, replace or
  remove nothing in the directory (`deployment choice`).
- **The revision only moves forward:** Every change writes revision one more than the greater of the
  file's revision and the greatest revision a pass has signed from, which the publisher records in
  its state. So a change to a file restored from an older copy still writes past every revision
  already signed.
- **In the pass (`--links FILE` on `valley-web-publish`):** On its first signing attempt and on
  every retry after a refusal, the pass reads the file under the links lock, after it checks the
  policy and immediately before it signs. Every change to the file holds the same lock, so once a
  revoke has finished, no pass signs the revoked credential. The pass signs one `binding` record for
  each active credential into every authorization it signs, including an authorization that keeps
  access because a project's policy could not be read. Under the module, the pass reads the file
  directly through the group `valley-web-links`. A file that cannot be read or does not parse fails
  the pass closed: the pass signs and sends an authorization with no bindings, then exits non-zero
  and says why. If the file is missing or empty, the pass treats it as holding no credentials and
  succeeds; if the file's directory is missing, the pass takes no lock and also succeeds with no
  credentials. A pass that can sign nothing, such as when the instance repository cannot be read,
  delivers nothing, and a revocation waits for the next pass that signs. Bindings never appear in a
  content manifest or in the export.
- **Delivery record (`links-delivery` in `--state`):** Records the greatest credential file revision
  a pass has signed from (written under the links lock before the authorization is signed), along
  with the sequence of the last authorization the receiver acknowledged and the file revision whose
  links it carried (`0` when it carried none read from a file). The pass and every verb read it
  without following a symbolic link or waiting on a FIFO, and refuse anything but a regular file of
  at most 4 KiB.
- **Restore:** Restoring the host from a backup restores the credential file and the publisher's
  state as they were at the backup. The next pass carries the restored file's links, so a credential
  revoked after the backup is active again. To cut off every link after a restore, or after the edge
  loses its state, follow the recovery steps in [the guide](./guide.md). The order matters: revoke
  everything, deliver an authorization with no bindings, confirm that `browser/state` exists, and
  only then issue new links. `valley-web` creates the browser state only under a stored
  authorization that carries no link binding (`implemented`, `web/readerstate/state.go`), so issuing
  replacements first can prevent initialization. While the state is unavailable, `valley-web` serves
  a request without the session cookie as `anyone`. It answers `503` to a `GET` or `HEAD` request
  that carries the session cookie, whether the cookie is malformed, revoked, or valid, and to a
  redemption or a logout that passes the request checks, because it checks that the state is usable
  before it validates the token (`implemented`, `web/readerstate/state.go`, `web/server/reader.go`).
  Once the state is usable, a request with an invalid session is served as `anyone` (`implemented`,
  `web/server/reader.go`). `web-push-e2e` checks this recovery.

#### Web export upload

The publisher uploads an export to the receiver in three steps. Every response body is JSON. A full
upload is two requests plus one `PUT` for each needed body. Package `export` defines the paths,
reply schemas, and checks for each step, and `valley-web-receive` serves them.

- **The token:** Every request carries `Authorization: Bearer <token>` with the receiver's
  configured token (`export.BearerHeader`). If a request does not carry that exact header, the
  receiver refuses it before reading the body with status `401`, `WWW-Authenticate: Bearer`, and
  refusal code `unauthenticated` (`export.CarriesToken`). Both the publisher and the receiver read
  the token file with `export.ReadToken`, which requires one line of 32 to 256 visible ASCII
  characters (`0x21` to `0x7e`) with an optional trailing newline.
- **Caps at step 1:** After `export.VerifyManifest` admits a manifest, `Manifest.CheckSizes` refuses
  it as `too-large` when any declared body exceeds the receiver's single-body cap or when the unique
  declared bodies together exceed the receiver's upload cap. A body declared twice under one SHA-256
  counts once.

| Step | Request                                                                       | Reply                                                                                                                                                                                                                               |
| :--- | :---------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1    | `POST /web-export/v2/manifest` with the signed manifest                       | `200` and `valley-web-inventory/v2`: `active` (the served export's `sequence` and content `digest`, or `null`), `holds` (each project's `source_tip` with a verified repository), and `needs` (bodies to send, `export.json` first) |
| 2    | `PUT /web-export/v2/<sequence>/<sha256>` for each needed body, with its bytes | `204` once the body has been verified and staged                                                                                                                                                                                    |
| 3    | `POST /web-export/v2/<sequence>/commit` with an empty body                    | `200` and `valley-web-committed/v2`: the `sequence` activated                                                                                                                                                                       |

- **Named projects:** The inventory requests a bundle only for a project that the stored
  authorization names, and a commit builds a repository only for such a project. When no
  authorization is stored, the inventory requests no bundle and a commit builds no repository.
- **Held repositories:** When the receiver's active generation still holds a project's repository at
  the manifest's `source_tip`, the inventory lists that project in `holds` and omits its bundle from
  `needs`. On commit, the new generation copies `refs/heads/main` from the held repository
  (`export.CarryRepo`). If `active.digest` matches the publisher's `Export.Digest` and `needs`
  includes no bundles, the receiver already serves the same content and repositories. The publisher
  may then stop after step 1 without sending `export.json` or committing, and the next manifest it
  posts replaces the staged upload.
- **Retries:** Posting the same manifest again keeps the staging directory and returns the same
  inventory minus any bodies already staged. This works only while the manifest is still admissible.
  A retried manifest is refused as `replayed` if the receiver has since accepted its sequence, as
  `superseded` if a staged upload has a later sequence, and as `out-of-window` if its signing time
  is more than 72 hours behind the receiver's clock. A body that is already staged still passes the
  size cap, the `Content-Encoding` check, and the `Content-Length` check. After those, the receiver
  returns `204` without reading the request body again.
- **Body check (`export.StageBody`):** Before reading the request body, the receiver refuses a body
  whose declared `size` exceeds the receiver's cap (`too-large`), a request with a
  `Content-Encoding` header (`content-encoding`), or a request whose `Content-Length`, when given,
  does not equal the declared `size` (`size-mismatch`). A request with no known length skips that
  comparison. The receiver then counts the streamed bytes and refuses a body that is shorter or
  longer than `size` (`size-mismatch`). While reading, it hashes the stream with SHA-256, reads at
  most `size + 1` bytes, and writes to a temporary file inside the upload's `bodies/` directory.
  Once the byte count and SHA-256 match the manifest, it syncs and renames the temporary file to
  `bodies/<sha256>`. Nothing is written outside the upload's staging directory. The temporary file
  and the staged body have mode `0600`.
- **Bundle acceptance (`export.AcceptBundle`):**
  1. Read the bundle header. The receiver reads at most 64 KiB + 1 byte of the file, so that it can
     tell when the header is too long, and never buffers a line past that bound. Require a v2 or v3
     git bundle header with no prerequisite commits.
  2. Require the header to list exactly one ref, `refs/heads/main`, at the project's declared
     `source_tip`.
  3. Initialize a fresh bare repository and fetch the bundle into it with the refspec
     `refs/heads/main:refs/heads/main`, `--no-tags`, `transfer.fsckObjects=true`, and
     `core.fsync=all`.
  4. Verify that the repository holds `refs/heads/main` at `source_tip` and no other ref.
  5. Write the repository's commit-graph with `git commit-graph write --reachable`.

  A bundle that fails any of these checks is refused as `bad-bundle`. Failing to open the bundle
  file, to initialize the repository, or to list its refs is an operational error, not a refusal of
  the bundle. Either way, no repository is left behind.

- **Reachability (`export.Reachable`):** A git bundle can contain objects that `refs/heads/main`
  does not reach. When serving a repository, browsing serves a commit only when `export.Reachable`
  confirms that it is a commit reachable from `source_tip` and that its object ID has the same
  length as `source_tip`.
- **Commit outcome:** A commit has succeeded once `Store.Activate` has written the upload's sequence
  to `high-water` and swapped the `current` symlink to the new generation. The receiver then replies
  `200` with `valley-web-committed/v2`. A later failure while syncing the swap to disk or deleting
  old generations, stale staging directories, and `trash/` does not change the `200` reply. `Store`
  passes that failure to the `report` callback given to `export.OpenStore` for the receiver to log.
  The next sweep retries failed deletions, but it does not retry a failed directory sync. Recovery
  at `OpenStore` returns at once when `current` already names the `high-water` generation. It
  restores the swap after a crash only when the two differ. A commit that fails before `current` is
  swapped leaves the previous export active. If it failed after `high-water` was written, its
  sequence is accepted, and retrying the commit is refused as `replayed`. The publisher's next
  manifest, signed later, replaces the upload.
- **Refusals:** A refused request returns the code's HTTP status and a `valley-web-error/v1` JSON
  object:
  `{ "schema": "valley-web-error/v1", "error": <code>, "message": <string>, "high_water" (with replayed), "needs" (with incomplete) }`.
  The `error` code is stable for programs to act on; `message` is human-readable text.

| Code                  | HTTP  | Step | Meaning                                                                                                   |
| :-------------------- | :---- | :--- | :-------------------------------------------------------------------------------------------------------- |
| `unauthenticated`     | `401` | 1-3  | The request does not carry the receiver's token.                                                          |
| `too-large`           | `413` | 1, 2 | A manifest over 64 KiB, a body declared larger than the receiver's cap, or bodies over its upload cap.    |
| `bad-signature`       | `403` | 1    | The manifest does not open under the pinned key.                                                          |
| `bad-manifest`        | `400` | 1    | The manifest's text is not a valid manifest.                                                              |
| `wrong-instance`      | `403` | 1    | The manifest is from another instance.                                                                    |
| `wrong-destination`   | `403` | 1    | The manifest is for another receiver.                                                                     |
| `replayed`            | `409` | 1, 3 | The sequence is not greater than the high-water mark. The publisher waits for its clock to pass the mark. |
| `out-of-window`       | `403` | 1    | The manifest was signed more than three days ago, or more than a minute ahead.                            |
| `superseded`          | `409` | 1-3  | A newer manifest is staged.                                                                               |
| `no-manifest`         | `404` | 2, 3 | Nothing is staged for the sequence.                                                                       |
| `not-declared`        | `404` | 2    | The manifest declares no body with that hash.                                                             |
| `content-encoding`    | `415` | 2    | The body was sent with a `Content-Encoding`.                                                              |
| `size-mismatch`       | `400` | 2    | The body's size is not the declared size.                                                                 |
| `hash-mismatch`       | `422` | 2, 3 | The body's SHA-256 is not the declared one.                                                               |
| `unreadable`          | `400` | 1, 2 | The request body could not be read.                                                                       |
| `incomplete`          | `409` | 3    | A needed body has not verified; `needs` lists what is still needed.                                       |
| `bad-export`          | `422` | 3    | `export.json` is not a valid export, or disagrees with the manifest.                                      |
| `bad-bundle`          | `422` | 3    | A bundle fails acceptance.                                                                                |
| `stale-basis`         | `409` | auth | An authorization whose `basis` is not the stored authorization's sequence.                                |
| `unsupported-version` | `410` | any  | A request under `/web-export/v1/`, from a publisher older than the receiver.                              |

A refused upload leaves the active export as it was.

#### Web export publisher

`valley-web-publish` ([`web/cmd/valley-web-publish/`](../web/cmd/valley-web-publish/)) builds an
export of every project on a valley host that has an effective reader at the destination, and
uploads it. One run is one pass.

```sh
valley-web-publish --instance-repo /srv/git/valley.git --instance valley-host \
  --destination example.org --host valley-config.json --receiver https://example.org \
  --receiver-token receiver-token --principals principals.json
```

- **Before a pass:** The publisher reads `--host` and checks its groups and placements with
  `export.CheckNames` (see [Groups and web URLs](./architecture.md#groups-and-web-urls)). If the
  declaration fails any check, the publisher exits with status `1` before taking the lock.
- **The policy path:** Every pass starts with the policy path, which is the only writer of
  authorizations. In order, it:
  1. takes an exclusive `flock(2)` lock on `<state>/authorization.lock`;
  2. reads the export key, or creates one on first start;
  3. fetches the instance repository and reads the read grants (as steps 3 and 4 of the content pass
     describe) into its own caches under `$XDG_CACHE_HOME/valley-web-publish/policy/`;
  4. for each project in a group that a read grant of any principal covers, reads `main` and
     `policy/read` from the project's repository beside `--instance-repo`;
  5. allocates the next sequence from `<state>/authorization-sequence` (written durably before use)
     and signs an authorization naming each project that has an effective reader, with those
     readers;
  6. releases the lock and posts the authorization to the receiver. Once the receiver stores it, the
     publisher records it in `<state>/authorization` as the last authorization acknowledged.

  The policy path runs no `valley` command and reads no plan, knot, or bundle, so no project's graph
  holds it up. When a project's `main` or `policy/read` cannot be read, the project keeps only the
  readers from the last acknowledged authorization that a current grant still covers under that
  authorization's publication identity, and it gains no reader. The authorization then carries that
  acknowledged authorization's sequence as its `basis`, so the receiver stores it only while it
  still holds that exact sequence. With no acknowledged authorization recorded, the project keeps
  nothing. That check is incomplete: the authorization keeps the `checked` time of the last complete
  check, the publisher still signs and sends it, and the pass then fails before doing any content
  work. If the instance repository or registry cannot be read, the policy path fails and signs
  nothing. With `--policy-only`, the pass ends after the policy path and takes no other lock.

- **Sending the authorization:** On a failure in transit, a status with no refusal, or `unreadable`,
  the publisher retries sending the same authorization (pausing 2 seconds and doubling the pause
  each time, for up to five attempts). A `replayed` or `stale-basis` refusal means the receiver
  holds an authorization the publisher's record does not match, such as after the publisher's state
  is restored from an older backup. The policy path then rechecks the policy and signs a new
  authorization above the refusal's `high_water` (up to three times), never resending an earlier
  authorization. That new authorization keeps no access an incomplete check could not confirm, and
  carries no `basis`. A `404` means the receiver is older than the publisher, and the pass fails
  with instructions to upgrade the edge first. Any other refusal fails the pass.
- **The content pass:** In order, the content pass:
  1. takes an exclusive `flock(2)` lock on `<state>/lock`, waiting for a pass that holds it;
  2. checks the state and the caches against `--max-storage`;
  3. fetches the instance repository's `main`, `refs/the-valley/projects` and `--registry-ref` into
     the publisher's own bare repository, `$XDG_CACHE_HOME/valley-web-publish/origin.git`, whose
     `origin` is `--instance-repo`. It fetches them once for the whole pass. It requires that `main`
     carry `policy/instance` and no `policy/valley`;
  4. reads the read grants at `--destination` from the identity registry in `--registry-dir` at the
     commit of `--registry-ref` it fetched;
  5. runs `valley plan --all --json` and `valley pending --all --json` in the pointer repository,
     `$XDG_CACHE_HOME/valley-web-publish/_pointer.git`, so the CLI discovers the projects through
     `refs/the-valley/projects` and the signers through `refs/the-valley/signers`.
     `VALLEY_KNOWN_SIGNERS` and `VALLEY_INTEGRATOR_SIGNER` are removed from the CLI's environment.
     Each listing must name exactly the projects the fetched `refs/the-valley/projects` lists;
  6. for each project that the host declaration places in a group and that a read grant of any
     principal covers (by project name or `"all"`), fetches `main` from the URL in the pending
     listing into a mirror, `$XDG_CACHE_HOME/valley-web-publish/repos/<project>.git`, and reads the
     project's own `policy/read` at that `main`;
  7. runs `valley knot show --project <project> <id> --json` in the publisher's own bare repository,
     for every knot of every exported project;
  8. builds the export with `export.Build`, and checks the state and the caches against
     `--max-storage` again;
  9. makes the bundles, each within what `--max-bundles` and `--max-storage` leave;
  10. uploads the export, or writes it to `--out`.
- **One instance:** A pass fetches the instance repository's `main` once in step 3 and reads only
  the instance that `--instance-repo` names (see
  [One pass, one instance](./architecture.md#one-pass-one-instance)).
- **Visibility:** A project is exported when it has an effective reader at the destination and the
  host declaration places it in a group. An effective reader is a principal that the project's own
  `policy/read` names and that a read grant at an `edge-read` boundary for `--destination` covers
  with the identity the policy declares, including `anyone`. `--host` gives the project its `group`.
  The authorization names each exported project with its effective readers. Every other project is
  not exported: one that no grant covers, one in no group, one with no `main`, one with no
  `policy/read`, one whose policy `schema/read.cue` rejects or that names another project, and one
  whose policy names no principal a grant covers. When a read grant names a project that has no
  group in `--host`, the publisher warns on `stderr` and skips reading its `policy/read`. An invalid
  policy or registry is reported on `stderr`. A missing or invalid registry grants nothing, so the
  pass builds an empty export.
- **Read failures:** A failure to read aborts the pass. The pass then writes no output export and
  uploads nothing, though it may already have written the caches it reads through. The pass fails if
  either schema fails to load, if the instance repository or its project list cannot be fetched, or
  if `valley plan` or `valley pending` lists a different set of projects than
  `refs/the-valley/projects` (which happens when project discovery falls back to the pointer
  repository alone). For any project a read grant selects, the pass also fails if the pending
  listing reports a read error or gives no URL, if `main` cannot be fetched, or if `git` or `cue`
  fails to run on its `policy/read`. When reading the registry or a project policy, any `cue`
  failure other than exit status 1 — failing to start, crashing, being killed, or exceeding the
  1-minute timeout — aborts the pass. `export.Build` also fails if the plan listing could not read
  an exported project, so a transient read error never drops one from the export.
- **Reading a policy or the registry:** Before reading any document, the pass runs
  `cue vet -c=false` on each schema file alone and fails if either schema does not load. It then
  reads documents through [`readaccess`](../readaccess/read.go). It walks the path in the commit
  (`policy/read/` or `--registry-dir`) with `git ls-tree` and reads each regular `*.cue` file with
  `git cat-file`, without a checkout. If a directory entry's name contains a slash, is `.` or `..`,
  or appears twice, the document is invalid and no files are copied. Otherwise, the reader writes
  the files into a temporary directory with no `cue.mod` (so `cue` resolves only standard-library
  imports), strips `CUE_*` environment variables, and runs `cue export --out json` with the schema
  and the files. A document is invalid if `cue` exits with status 1. After `cue export` succeeds,
  the Go reader decodes the exported JSON with [`exactjson`](../exactjson/exactjson.go). The decode
  refuses a key that is not a field of the struct it is read into, spelled exactly, a key that
  appears twice in one object, and a value of the wrong JSON type. So a document that redeclares a
  schema definition cannot add a field, such as `Grants` beside `grants`, that the reader would take
  for the schema's. The registry's `keys`, `external`, `genesisGovernance`, `externalGovernance` and
  `readScopes` are kept as raw JSON, checked only for a key repeated in one object. The reader then
  checks again the values it acts on. For `policy/read`, it checks the project name against the
  repository, the publication identity, and every reader name. For the registry, it checks every
  principal name and `expires` date. For each grant of an unexpired principal and of `anyone`, it
  checks that the boundary is declared, that `anyone`'s grants are at `edge-read` boundaries, and
  that a grant at another boundary names no `projects`. At an `edge-read` boundary, it checks the
  boundary's `destination` and the grant's project names and identities. The Go reader does not
  check boundary names, grant names, other boundary kinds, principal kinds, keys, or what `genesis`
  must be: those rest on `cue` and `schema/identity.cue`. A policy is also invalid if it has more
  than 32 files, a file over 64 KiB, or more than 1 MiB of exported JSON; a registry is invalid if
  it has more than 64 files, a file over 1 MiB, or more than 8 MiB of exported JSON.
- **Output bounds:** The pass holds at most 64 MiB of what a `valley` command prints on stdout, and
  4 MiB of the `git` output it captures. A command that prints more aborts the pass. A git bundle is
  not captured output: `git bundle create` writes into a file that may grow only into the room
  `--max-bundles` and `--max-storage` leave, and a larger bundle makes the pass send nothing.
  `readaccess` holds `cue vet` to 4 MiB of stdout, `cue export` to 1 MiB for a read policy and 8 MiB
  for the registry, and its own `git` commands to 4 MiB. `git ls-tree` output or `cue export` output
  past its bound makes that policy or registry invalid instead of aborting the pass. The pass keeps
  the first 64 KiB of what `git` and `cue` print on stderr, for its messages. What a `valley`
  command prints on stderr passes through to the pass's own stderr.
- **Bundles:** Each exported project's bundle is what `git bundle create - refs/heads/main` prints
  in its mirror. The pass writes it to a temporary file, and keeps it as
  `$XDG_CACHE_HOME/valley-web-publish/bundles/<project>/<source-tip>.bundle`. A bundle is made once
  per source tip, so the body a manifest declares for a tip is the same in every pass. The pass
  checks with `git bundle list-heads` that the bundle carries `refs/heads/main` at the source tip.
  Before it makes any bundle, it deletes the bundles of a project's earlier tips, the bundles of
  projects the export does not hold, and any partial bundle an earlier pass left.
- **Size bounds:** A bundle carries the whole history of `main`, as the export requires.
  `--max-bundles` bounds the bundles of one export together. `--max-storage` bounds the state
  directory, `$XDG_CACHE_HOME/valley-web-publish`, and the CLI's `$XDG_CACHE_HOME/valley` together.
  - Every pass checks `--max-storage` before fetching anything, before writing or replacing a
    repository cache, before and after each `valley` command, and after reading the valley. That
    final check runs even when the export digest matches the last acknowledgement and the pass skips
    uploading.
  - The pass writes each bundle only into the room that both bounds leave. When a bundle is larger,
    the pass stops writing at that room. It deletes what it wrote of that bundle and every bundle it
    made in the pass, and fails.
  - The publisher's repository caches and the CLI's caches borrow objects from absolute local
    repository paths through Git alternates. They copy no history. Before replacing each cache, the
    publisher checks that its complete metadata fits alongside the existing storage. It checks
    storage again before installing the replacement and removes partial replacements on failure.
  - The pointer repository is built in memory and staged within the same storage budget. Collection
    reserves room for the CLI's ref metadata before each command and checks storage afterward.
  - Before collection, the publisher reads the read grants, stages a CLI cache for each project in a
    group that a read grant of any principal selects, and removes all other CLI caches. During each
    CLI command, the cache parent directory is made read-only (`0500`). Existing caches remain
    usable, while project discovery and foreign knot references cannot create unstaged caches. The
    CLI therefore reports unselected projects as unreadable without touching their repositories, and
    the publisher does not export them; an unreadable repository for an unselected project never
    fails a pass. The next pass restores write permissions on the cache parent before staging,
    including after an interrupted run.

  A pass that fails on a bound sends and writes nothing.

- **Skipping an unchanged export:** The pass computes `Export.Digest`. It sends no content when the
  last acknowledgement names the same receiver, destination, and digest, is newer than `--recheck`,
  and the receiver's reply to the authorization reports the same `active` digest and an empty
  `missing` list. Otherwise, the pass posts a manifest. When the inventory's `active.digest` matches
  the export's digest and `needs` lists no bundle, the pass stops after step 1 of the upload. Either
  way, the acknowledgement records the sequence the receiver reported (the inventory's active
  sequence or the committed sequence). A refused upload attempt records nothing. When a receiver has
  lost its state, its authorization reply reports `active` as `null`, and the pass uploads the full
  export.
- **Sequence:** A manifest's sequence is the clock in Unix nanoseconds when it is signed. It must be
  greater than the greatest sequence the receiver is known to have accepted: the acknowledged one,
  or the `high_water` of a `replayed` refusal. When the clock is behind that mark by at most two
  minutes, the pass waits for the clock to pass it. Otherwise the pass fails, and the next pass
  tries again.
- **Retries:** A pass makes at most five upload attempts.

  | Reply                                                           | What the pass does                                                                     |
  | :-------------------------------------------------------------- | :------------------------------------------------------------------------------------- |
  | A failure in transit, a status with no refusal, or `unreadable` | Pauses, 2 seconds and then twice as long each time, and posts the same manifest again. |
  | `incomplete`                                                    | Posts the same manifest again and sends what the inventory still needs.                |
  | `replayed`                                                      | Signs a new manifest once the clock has passed `high_water`.                           |
  | `superseded`, `no-manifest`                                     | Pauses, and signs a new manifest.                                                      |
  | `out-of-window`                                                 | Fails the pass, naming the signing time, without a retry.                              |
  | Any other refusal                                               | Fails the pass without a retry.                                                        |

- **Requests:** Each body is sent with its declared byte size in `Content-Length` and without
  `Content-Encoding`. The HTTP client connects directly to `--receiver`, ignores proxy environment
  variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`), and refuses HTTP redirects. A manifest post
  times out after 2 minutes and a commit after 10 minutes. A body upload times out after 2 minutes
  plus 1 second for each 256 KiB of the body, up to 30 minutes. The client closes a connection idle
  for 15 seconds, and pings an HTTP/2 connection that receives nothing for 30 seconds, closing it
  when no reply comes within 15 seconds. Before each upload retry, it closes its idle connections.
  Any response body over 1 MiB fails the request.
- **`--out`:** The pass writes what it would send to `<dir>`: `authorization` (the signed
  authorization), `manifest` (the signed manifest), `export.json`, and `bundles/<project>.bundle`.
  It writes them in a temporary directory beside `<dir>` and renames it into place, so a reader
  never sees a partial directory. A pass with `--out` signs with the same key, allocates a sequence
  from the authorization counter, and neither reads nor writes the acknowledgement.
- **State directory:**

  ```text
  <state>/lock                    flock(2) lock held for the whole of a content pass
  <state>/authorization.lock      flock(2) lock held while the policy path checks the
                                  policy, allocates a sequence and signs
  <state>/authorization-sequence  the greatest authorization sequence allocated, in decimal
  <state>/authorization           the last authorization the receiver acknowledged, as its
                                  signed note
  <state>/key                     the export key: Ed25519, PKCS #8 in PEM, mode 0400
  <state>/verifier                the key's verifier line, <instance>/web-export+<hash>+<base64>
  <state>/acknowledged            valley-web-publish-acknowledged/v1: receiver, destination,
                                  digest, sequence, and when the receiver replied
  ```

  An unreadable counter fails the pass rather than resetting to zero. If the counter file alone is
  lost, the counter starts at 1, and the receiver's first `replayed` refusal advances it above the
  receiver's `high_water`. If the whole state directory is lost, the export key is lost with it: the
  next pass makes a new key, and the receiver refuses its authorizations and manifests as
  `bad-signature` until the receiver pins the new verifier line.

  The key is made under a temporary name and renamed into place, so a start that is killed leaves no
  key, and the next start makes one. Every pass compares the key's verifier line with
  `<state>/verifier`. When the line differs, for a new key or a new `--instance`, the pass writes it
  there and prints `valley-web-publish: the export key's verifier line is <line>`. The receiver pins
  that line. The private key is never printed.

#### Web export receiver (`valley-web-receive`)

`valley-web-receive` ([`web/cmd/valley-web-receive/`](../web/cmd/valley-web-receive/)) receives
uploads from `valley-web-publish` into a state directory using the three-step protocol in
[Web export upload](#web-export-upload), and `valley-web` serves the activated export. The flake
builds it as the `valley-web-receive` package with its `git` binary path fixed at build time.

```sh
valley-web-receive --state /var/lib/valley-web/store --listen 192.0.2.10:8081 \
  --instance valley-host --destination example.org \
  --verifiers /etc/valley-web/verifiers --token-file /run/keys/valley-web-receiver-token
```

- **Flags:**
  - `--state FILE` (required): The store's descriptor file. When `FILE` does not exist,
    `export.OpenStore` creates it and the payload directory `v2/` beside it, and completes any
    activation interrupted by a crash (see [Web export receiver state](#web-export-receiver-state)).
    It refuses a directory. The receiver is the store's only writer.
  - `--listen ADDR` (required): TCP listen address. Port `0` picks a free port.
  - `--instance NAME`, `--destination NAME` (required): Instance name and destination name required
    in every manifest.
  - `--verifiers FILE` (required): File of publisher verifier lines, one per line, with blank lines
    and `#` comments skipped. The publisher writes its verifier line to `<state>/verifier`. Every
    manifest must open under one of these keys.
  - `--token-file FILE` (required): File holding the bearer token required on every request, read
    with `export.ReadToken` (matches the file passed to the publisher's `--receiver-token`).
  - `--max-body SIZE` (default `1G`): Maximum declared byte size of a single body.
  - `--max-upload SIZE` (default `2G`): Maximum total declared byte size of the unique bodies in a
    single manifest.
  - `--max-storage SIZE` (default `8G`): Best-effort cap on disk bytes used by the state directory,
    including held generations, the staged upload's bodies, and a built repository for each project
    in the upload. A manifest whose upload would exceed this cap is refused as `too-large` at step
    1, and a commit whose built repositories exceed it is refused as `too-large` at step 3. The hard
    bound on disk usage is the filesystem the state directory lives on (see
    [Bounds](./architecture.md#bounds)).

  A `SIZE` is a positive byte count, optionally suffixed with `K`, `M`, `G`, or `T` for KiB, MiB,
  GiB, or TiB.

- **Running:** Once listening, the receiver prints `valley-web-receive: listening on <addr>` on
  `stderr`. It logs each refusal and failure with the request's method, path, and remote address,
  each activated sequence, and any error passed to `export.OpenStore`'s report callback. It never
  logs the token, and an unreadable or invalid token file or verifier file is reported without its
  contents. On `SIGINT` or `SIGTERM`, the receiver stops accepting new connections, gives in-flight
  requests 10 seconds to finish, then closes their connections, which kills the process group of any
  running commit's `git`. It waits up to 5 seconds more for those requests and their `git`
  subprocesses to exit. A commit stopped while it waits for the store lock, builds or checks
  repositories, or waits for body writers leaves the active export unchanged. Once a commit passes
  its last check of the request's context, after every repository is built and checked, it does not
  stop: it moves the generation into `generations/`, writes `high-water`, and swaps `current`. A
  receiver that exits during those steps leaves what a crash leaves: the next start activates the
  generation if `high-water` names it, and discards it otherwise. The receiver exits `0` after a
  clean stop, `1` on a runtime failure, and `2` on invalid flags. `--help` prints usage on `stderr`
  and exits `0`.
- **Routes:** The receiver checks the bearer token first on every request. Authenticated requests
  use four routes:

| Route                                | Method | Step              |
| :----------------------------------- | :----- | :---------------- |
| `/web-export/v2/authorization`       | `POST` | the authorization |
| `/web-export/v2/manifest`            | `POST` | 1, the manifest   |
| `/web-export/v2/<sequence>/<sha256>` | `PUT`  | 2, one body       |
| `/web-export/v2/<sequence>/commit`   | `POST` | 3, the commit     |

`<sequence>` is a positive decimal integer with no leading zero, and `<sha256>` is 64 lowercase hex
digits. Any path under `/web-export/v1/` answers `410` with `unsupported-version` and a message
instructing the caller to upgrade `valley-web-publish`. Any other path answers `404` with an empty
body, and any other method on one of these paths answers `405` with an `Allow` header and an empty
body.

- **Limits:**

| Limit                                      | Value        |
| :----------------------------------------- | :----------- |
| Upload requests running at once            | 4            |
| Authorization requests running at once     | 2            |
| An authorization request, from its headers | 30 seconds   |
| Connections open at once                   | 32           |
| Request headers: time to arrive, and size  | 10 s, 16 KiB |
| A manifest request, from its headers       | 1 minute     |
| A body request, from its headers           | 30 minutes   |
| A commit request, from its headers         | 30 minutes   |
| An idle connection                         | 1 minute     |

An upload request beyond 4 running at once, or an authorization request beyond 2, answers `503` with
`Retry-After: 5` and an empty body. Upload and authorization slots are counted separately, so
uploads that fill all 4 upload slots still leave room for an authorization. A body upload arriving
while another request is already staging the same body of the same upload also answers `503` with
`Retry-After: 5`. A connection beyond 32 open at once waits in the listen queue. Unauthenticated
requests take no request slot. `OPTIONS *` is handled like any other request, answering `401`
without the token and `404` with it. A manifest or commit request waiting for the store lock stops
waiting when its time limit expires or its client disconnects. Any internal failure that is not a
refusal answers `500` with an empty body; the publisher retries both `500` and `503` as failures in
transit.

- **The staged upload:** The receiver tracks the newest staged upload in memory. A body or commit
  request for a newer sequence is refused as `no-manifest`, and one for an older sequence is refused
  as `superseded`. A body request still running when a newer manifest discards its upload is stopped
  and refused as `superseded`. A body request still running when a commit removes its upload's
  bodies, or arriving after a commit has already activated that upload, is refused as `no-manifest`.
  After a restart, the receiver holds no staged upload in memory until the publisher signs and posts
  a new manifest.

- **The container image:** The `valley-web-image` package is a container image built with
  `dockerTools.buildLayeredImage`. It holds `valley-web` and `valley-web-receive` at `/bin`, and the
  `git` both run. Each program runs `git` at the Nix store path it was built with, which the image
  holds. The image puts no `git` at `/bin/git`.

  | Path or setting        | Value                                                              |
  | :--------------------- | :----------------------------------------------------------------- |
  | `/etc/passwd`          | `valley-web-receive` (uid 990) and `valley-web` (uid 991), gid 990 |
  | `/etc/group`           | `valley-web` (gid 990)                                             |
  | `/var/lib/valley-web`  | The image's one volume: owner 990, group 990, mode `0750`          |
  | Default user           | `valley-web`                                                       |
  | Entrypoint and command | None: each container names `valley-web` or `valley-web-receive`    |

  `nix build .#valley-web-image` writes the image as a gzipped tar archive that `docker load` and
  `podman load` read. The image tag is its Nix store path hash.

#### Web export receiver state

The receiver keeps every accepted export as a generation in one store (`export.OpenStore`). Both
programs take the store's descriptor file as `--state`, and the store keeps its payloads in `v2/`
beside the descriptor:

```text
<dir>/store                       the descriptor: one line, the-valley/web-store/v2
<dir>/v2/lock                     flock(2) lock serialising Stage, Activate, Prune and OpenStore
<dir>/v2/authorization.lock       flock(2) lock serialising Authorize and a prune's deletions
<dir>/v2/serving.lock             flock(2) lock: shared by valley-web from its last check of the
                                  authorization to a response's headers, exclusive while
                                  Authorize renames the authorization into place
<dir>/v2/authorization            the newest authorization admitted, as its signed note
<dir>/v2/high-water               the greatest content sequence accepted
<dir>/v2/current                  symlink to generations/<sequence>
<dir>/v2/generations/<sequence>/  one generation: export.json and repos/<project>.git
<dir>/v2/staging/<sequence>/      one upload until it is committed:
    bodies/<sha256>               verified bodies written by StageBody
    export.json                   moved from bodies/ during Activate
    tmp/<project>.git             a repository being built
    repos/<project>.git           a repository once accepted and synced
<dir>/v2/trash/                   generations and repositories renamed away before deletion
```

- **The descriptor:** `OpenStore` refuses a `--state` path that is a directory or a file whose
  contents differ from `the-valley/web-store/v2`. When the descriptor does not exist, `OpenStore`
  creates `v2/` first and writes the descriptor last, durably. `OpenReadOnly` enforces the same
  checks and requires both the descriptor and `v2/` to exist. Binaries from the first store layout
  expect a directory for `--state`: a first-layout `valley-web` exits `1` reporting that the
  descriptor is not a directory, and a first-layout `valley-web-receive` exits `1` when it cannot
  create a directory there. Pointed at `v2/`, first-layout binaries find no `active` symlink and no
  `exports/` directory, so they serve nothing from the store. In addition, each generation holds
  repositories only for projects that the authorization named when the generation was built, so a
  rollback cannot expose unauthorized repositories.
- **Nothing outside the store:** The receiver writes and deletes nothing outside the descriptor and
  `v2/`. `OpenStore` refuses a `--state` that is a directory before it creates anything. State of
  the first store layout in the descriptor's directory stays there until the operator deletes it
  (see [Upgrading the edge and the host](#upgrading-the-edge-and-the-host)).

- **Activation (`Store.Activate`):** Holding an exclusive `flock(2)` on `<dir>/v2/lock`, `Activate`
  runs these steps in order:
  1. Refuse the upload if its `sequence` is not greater than `high-water` (`replayed`), if a newer
     manifest is staged (`superseded`), or if any needed body is missing (`incomplete`, with
     `needs`).
  2. Move `export.json` from `bodies/<sha256>` to `<staging>/<sequence>/export.json`, set its mode
     to `0644`, and check it against the manifest with `Manifest.CheckExport`. If `CheckExport`
     fails, remove `export.json` from staging so `Inventory` lists it as needed again.
  3. Build `repos/<project>.git` for each project named in the stored authorization that is not
     already in `repos/`, and remove any staged repository for any other project. For each project
     to build, it removes any leftover `tmp/<project>.git`, then builds the repository in
     `tmp/<project>.git` from the staged bundle with `AcceptBundle` or from the active generation's
     repository at the same `source_tip` with `CarryRepo`. It sets the file and directory modes in
     `tmp/<project>.git` (see **Modes** below), syncs every file and directory to disk, and renames
     the repository to `repos/<project>.git`. If `AcceptBundle` fails, the staged bundle is removed
     from `bodies/` so `Inventory` lists it as needed again. A build interrupted by a crash stays in
     `tmp/` and is rebuilt on the next commit.
  4. Stop any in-flight body writers for the upload (`Store.Writer`) and wait until each has closed
     and removed its partial file. Remove `bodies/` and `tmp/`, and verify that the staging
     directory holds only `export.json` and `repos/`, with a repository at `refs/heads/main` =
     `source_tip` for each project named in the authorization and no others.
  5. Set the mode of `repos/` and the staging directory to `0755`. Sync `export.json`, `repos/`, and
     the staging directory, rename `<staging>/<sequence>` to `generations/<sequence>`, and sync
     `generations/` and `staging/`.
  6. Write `<sequence>\n` durably to `high-water`.
  7. Swap `current` by renaming a new symlink (`generations/<sequence>`) over it.
  8. Sync `v2/`, sweep inactive generations that no reader holds, sweep staging directories with
     `sequence <= high-water` and `trash/`, and prune the repositories of any projects that the
     authorization withdrew while the commit ran.
- **Durability:** Every file and directory of a generation is synced to disk before `high-water`
  names its sequence. Git's `core.fsync=all` syncs what `git fetch` writes, but not the files
  `git init` creates beforehand, so `Activate` recursively syncs each repository before renaming it
  into `repos/`.
- **Modes:** The store sets the modes of the paths below explicitly, independent of the receiver's
  umask (see [Reading the state directory](./architecture.md#reading-the-state-directory)).
  - `staging/`, each upload directory inside it, and the upload's `bodies/` and `repos/` have mode
    `0700`.
  - `v2/` and `generations/` have mode `0755`. Inside each generation, every directory has mode
    `0755` and every file has mode `0644`, or `0444` when git wrote the file read-only.
  - The descriptor, `high-water`, and `authorization` have mode `0644` regardless of the umask. The
    store creates `trash/` with mode `0755`, the locks with mode `0644`, and each staged body with
    mode `0600`. The receiver's umask can narrow these creation modes.
  - `Activate` leaves any repository already in an upload's `repos/` unchanged. Each repository that
    the receiver builds gets the generation modes before it enters `repos/`. A repository staged by
    an earlier build of the receiver keeps the modes that build gave it. Whether any upload holds
    such a repository is a `deployment choice`.
  - The mode of the descriptor's parent directory is a `deployment choice`: `OpenStore` creates the
    directory if needed and leaves its mode unchanged. That directory's mode decides who can reach
    the store.
- **Reading (`Store.Open`):** A reader calls `Store.Open` once per request. `Open` resolves
  `current` and holds a shared `flock(2)` (`LOCK_SH`) on `generations/<sequence>` until the caller
  releases it (`export.ErrNoExport` if no export has been activated yet). Because a request serves
  everything from that single opened generation, a concurrent activation never mixes two generations
  in one response. An old generation is deleted only when a sweep can acquire a non-blocking
  exclusive `flock(2)` (`LOCK_EX | LOCK_NB`) on its directory, which fails while any reader holds
  it. Under that exclusive lock, the sweep renames the generation into `trash/` before removing its
  files. `Store.Prune` takes the same exclusive lock on the active generation before it renames a
  withdrawn project's repository into `trash/`.
- **Recovery (`export.OpenStore`):** When `OpenStore` opens the store, it locks `v2/lock`, recovers
  any interrupted activation, sweeps leftover directories, and prunes withdrawn repositories:
  - A crash before `high-water` is written leaves the previous generation at `current`, and the next
    `OpenStore` deletes the unactivated generation and any staging directory with
    `sequence <= high-water`.
  - A crash after `high-water` is written and before `current` is swapped is finished by the next
    `OpenStore`. Before swapping `current` to `generations/<high-water>`, `OpenStore` checks that
    generation: `export.json` must pass `export.Decode`, each project named in the stored
    authorization must have a repository, and each repository must pass `git fsck` and hold
    `refs/heads/main` at its `source_tip` and no other ref. If the check passes, `OpenStore` swaps
    `current` to that generation and syncs `v2/`.
  - If the generation fails the check, `OpenStore` passes the error to `report` and does not
    activate the generation. The previous generation keeps serving, the sweep deletes the damaged
    generation, and the publisher's next manifest replaces it.
  - A repository fails `git fsck` only when `git` exits on its own with a non-zero status and its
    output names a problem (`error: `, `missing `, `broken link from `,
    `fatal: not a git repository`, or `fatal: ... is corrupt`). Any other `git fsck` failure means
    the check did not finish: `git` was killed by a signal, failed to start, or exited without
    naming a problem (as when it runs out of memory). `OpenStore` then returns the error without
    running the sweep and deletes nothing, so the receiver can try again.
- **Fixture (`exporttest`):** Package `exporttest` builds a complete, valid export from a synthetic
  valley with a public project `app` and a hidden project `site`. It yields the export directory,
  the bundles, the signed manifest, and its verifier key, so tests for the publisher, the receiver,
  and the web server share the same bytes.

#### Upgrading the edge and the host

This release uses a v2 store layout and upload protocol and reads nothing from the first version.
Upgrading starts the edge on a new, empty store, and the publisher uploads the full export on its
next pass. Upgrade in this order:

1. **The edge first.** Upgrade `valley-web-receive` and `valley-web`, passing `--state <dir>/store`
   to both, where `<dir>` is the state directory. The receiver NixOS module sets this path
   automatically. Stop the first layout's receiver, then start the new one. On its first start, the
   receiver creates the descriptor and `v2/` and touches nothing else in `<dir>`. Until the host is
   upgraded, the edge serves nothing (every page shows "Nothing published yet") and the old
   publisher on the host fails each pass with `unsupported-version`.
2. **Then the host.** Upgrade `valley-web-publish`. On its next pass, the publisher sends an
   authorization and then uploads the full export, because the receiver's authorization reply
   reports no active export. To publish immediately, run
   `systemctl start valley-web-publish.service`.

3. **Then delete the first layout by hand.** Once the new receiver runs, delete the first layout's
   state from `<dir>`, beside the descriptor: `active`, `high-water`, `exports/`, `staging/`,
   `trash/` and `lock`. On NixOS:

   ```sh
   sudo sh -c 'cd /var/lib/valley-web && rm -rf active high-water exports staging trash lock'
   ```

   Leaving them is harmless: the first layout held public projects only, because its exports carried
   nothing else, and the new binaries never read them. The receiver deletes nothing outside its
   descriptor and `v2/`, so this step is the operator's.

If the host is upgraded before the edge, each pass fails when sending its authorization: the old
receiver answers `404`, and the publisher reports that the edge must be upgraded first. The edge
continues serving its existing export until upgraded.

Rolling the edge back to first-layout binaries serves nothing from the v2 store: those binaries
refuse the descriptor file, and find no first-layout state in `v2/`. Pointed at `<dir>` before step
3, they serve the first layout's last export, which held public projects only. After step 3, a
rolled-back deployment serves nothing until a first-protocol publisher uploads a full export to a
first-layout directory.

#### Web server (`valley-web`)

`valley-web` serves the active export in a receiver's store over HTTP, as the stored authorization
allows. For the projects the request's reader may read, it serves a projects page and a knots page
of all of them. For each of those projects, it serves the project's own knots page, one page per
knot, and a source browser over `main`, including a gzipped tar archive for each reachable commit.
When started with `--origin`, `valley-web` serves a request that carries a valid session cookie as
that session's principal, and serves every other request as `anyone` (see
[Reader sessions](#reader-sessions)). Without `--origin`, it serves every request as `anyone`.
Package `server` of the `web` module ([`web/server/`](../web/server/)) implements the HTTP handler,
and [`web/cmd/valley-web/`](../web/cmd/valley-web/) is the command. The flake builds it as the
`valley-web` package.

```sh
valley-web --state /var/lib/valley-web/store --listen 127.0.0.1:8080 --origin https://example.org
```

- **Flags:** `--state` and `--listen` are required.
  - `--state FILE` names the receiver's existing store descriptor. `valley-web` opens the store
    read-only with `export.OpenReadOnly` (see
    [Reading the state directory](./architecture.md#reading-the-state-directory)). It refuses a
    directory.
  - `--listen ADDR` sets the TCP address to listen on. Port `0` picks a free port.
  - `--origin URL` sets the public HTTPS origin readers reach, formatted as a browser sends it in an
    `Origin` header: `https://`, a lowercase host, and a port only when the port is not `443`. Any
    other `--origin` value exits `2`. Every `POST` to a reader page must carry this `Origin` header.
    Before opening the browser state, `valley-web` marks its process non-dumpable with
    `prctl(PR_SET_DUMPABLE, 0)` and refuses to start if that call fails (such as outside Linux). It
    then opens `browser/` beside the store descriptor, and refuses to start if that directory is
    missing, is a symbolic link, is owned by another user, grants any group or other permissions, or
    is locked by another running `valley-web`.
- **Running:** Once listening, `valley-web` prints `valley-web: listening on <addr>` on `stderr`. It
  logs runtime errors on `stderr`. On `SIGINT` or `SIGTERM`, it stops accepting new requests and
  gives in-flight requests up to 5 seconds to finish. It exits `0` after a clean stop and `1` on a
  runtime failure. On invalid flags, it prints usage on `stderr` and exits `2`. `--help` prints
  usage on `stderr` and exits `0`.
- **Routes:** The server answers `GET` and `HEAD`. Any other method answers `405` with
  `Allow: GET, HEAD`. When `--origin` is set, `/-/redeem` and `/-/logout` also answer `POST`, and
  their `405` responses carry `Allow: GET, HEAD, POST`. `/-/session` answers only `GET` and `HEAD`.

| Route                                                   | Page                                                                                                                 |
| :------------------------------------------------------ | :------------------------------------------------------------------------------------------------------------------- |
| `/`                                                     | `302` redirect to `/-/projects`, or to the root tree of the one project the reader may read                          |
| `/-/projects`                                           | The projects page: every project the reader may read, by group                                                       |
| `/-/knots`                                              | The knots page of every project the reader may read                                                                  |
| `/<group>/` and `/<group>`                              | The projects page of one group: the group's projects the reader may read                                             |
| `/<group>/<project>/` and `/<group>/<project>`          | `302` redirect to the root tree at the project's `source_tip`                                                        |
| `/<group>/<project>/knots`                              | The project's knots page                                                                                             |
| `/<group>/<project>/knots/<id>`                         | One knot                                                                                                             |
| `/<group>/<project>/source/`                            | `302` redirect to the root tree at the project's `source_tip`                                                        |
| `/<group>/<project>/source/tree/<commit>/<path>/`       | One directory and its README                                                                                         |
| `/<group>/<project>/source/blob/<commit>/<path>`        | One file                                                                                                             |
| `/<group>/<project>/source/log/<commit>`                | Up to 50 commits of history ending at `<commit>`, newest first                                                       |
| `/<group>/<project>/source/log/<commit>?from=<ids>`     | The next older page of that history, starting from the commits in `<ids>`                                            |
| `/<group>/<project>/source/archive/<commit>.tar.gz`     | The tree of `<commit>` as a gzipped tar archive, sent as an attachment                                               |
| `/<group>/<project>/source/archive/main.tar.gz`         | `302` redirect to the archive of the project's `source_tip`                                                          |
| `/<group>/<former name>` and `/<group>/<former name>/…` | `308` redirect to the same path under `/<group>/<project>`                                                           |
| `/<alias>` and `/<alias>/…`                             | `308` redirect to the same path under the group's name, or under `/<group>/<project>`                                |
| `/-/redeem` and `/-/logout`                             | Reader sign-in and sign-out pages, served only when `--origin` is set (see [Reader sessions](#reader-sessions))      |
| `/-/session`                                            | JSON reporting the credential ID of the current session's link, served only when `--origin` is set                   |
| `/-/…`                                                  | The server's own routes: `/-/projects`, `/-/knots` and the reader routes. Every other path under `/-/` answers `404` |

- **Groups:** `<group>` is the group's `name` in the export, and `<project>` is the project's web
  `name` in the export. Routes match the group's `name` and the project's web `name` rather than
  their identifiers. Names are matched in exact case. A project in the export without a group has no
  route. `/<group>` and `/<group>/` list the group's projects that the reader may read. When a group
  has none, `/<group>` and `/<group>/` answer `404`, the same as a path that does not exist, so the
  page never shows that a group exists. The server reads a path's first segment as an alias before
  it reads it as a group's `name`. If a group's `name` were also an alias, the alias would win.
  Package `export` refuses an export in which a group's `name` and an alias collide.
- **Aliases and former names:** A group's alias redirects to the same path under the group's `name`,
  and a project's short alias redirects to the same path under `/<group>/<project>`. A project's
  former name redirects to the same path under `/<group>/<project>`. These alias and former-name
  redirects are permanent (`308`) with no response body. Its `Location` header preserves the
  remainder of the path and the raw query string as sent, including percent-escapes, dot segments,
  and a trailing `?` with an empty query.
- **Landing:** When the reader may see exactly one project, `/` redirects to the root tree at that
  project's `source_tip`. When the reader may see more than one project, or none, `/` redirects to
  `/-/projects`. Because the target depends on the reader's view, the redirect carries the same
  headers and passes the same final authorization check as any rendered page.
- **Reserved paths:** Every path other than `/` and the server's own routes under `/-/` starts with
  a group's name or an alias. Names match `^[a-zA-Z0-9][a-zA-Z0-9._-]*$`, which always starts with a
  letter or digit. A group or a project may be named `source`, `knots`, `web-export`, or
  `robots.txt` and is served on every route (see
  [Groups and web URLs](./architecture.md#groups-and-web-urls)).

- **Authorization on every request:** Each request reads `v2/authorization` when it arrives, and
  re-parses it only when its bytes have changed. It serves only the projects its reader may see (see
  **One project-view filter**). Once the response is rendered, the request takes `v2/serving.lock`
  shared, reads the authorization again, and writes the response's headers (including for redirects)
  before it releases the lock and writes the body. A request waits for the lock only until its
  15-second deadline, or until its reader goes away. It then writes nothing it rendered: it answers
  `503`, or nothing to a reader that went away. If the authorization bytes changed, the server
  discards the rendered response and renders it again under the new authorization (up to three
  renders total, after which the request answers `503`). The receiver renames a new authorization
  into place under the same lock, exclusively, and replies only after it releases it. So a response
  whose headers are written after the receiver replies was checked against the new authorization. A
  response whose headers were written before continues to completion. A missing, unreadable, or
  invalid authorization serves no project: every `GET` and `HEAD` answers `503` with the page
  "Nothing published yet", and any other method answers `405`.
- **One project-view filter:** Every view is built through a single filter that takes the export,
  the authorization, and the request's reader, and returns the projects that reader may see. A
  reader sees a project when it belongs to one of the export's groups and the authorization grants
  read access to `anyone` or to the reader's own principal under the project's identity in the
  export. The server copies those projects for the reader, removing derived information about knots
  in other projects (see [Each reader's view](./architecture.md#each-readers-view)). From those
  copies it builds the projects page, the group pages, the knots pages, navigation, groups,
  cross-project references, the redirect from `/`, all alias and former-name redirects, and the
  source routes. Any project excluded by the filter answers `404` as if it did not exist and takes
  no `git` slot. A group with no remaining project has no alias.
- **One generation per request:** Each request renders its entire response from one generation's
  export. A source route that reads a repository opens the active generation with `Store.Open` after
  taking a `git` slot, and releases the generation once rendering finishes, before writing the
  response. If another generation has become active before `Store.Open`, the request releases its
  `git` slot, generation, and index, and starts again from the new generation. Activating a new
  export during a request does not change that request's response, and a sweep cannot delete the old
  generation until the request releases it. Before the first activation, every route answers `503`.
- **One read per generation:** Requests waiting for the same generation share one read, and the
  server keeps the newest generation's decoded `export.json`. A read that every waiting request
  abandons is cancelled, so a later request may read that generation again, as it may after the
  reserved slot's cancellation described below. A request opens its generation on disk only after
  the server has decoded that generation.
  - Each read runs in its own worker. The worker opens the active generation, holds it while reading
    and decoding `export.json`, and releases it when the read finishes. A request waiting for a read
    holds no generation.
  - At most 2 reads run at once (`server.MaxLoads`), using two worker slots: one general slot and
    one slot reserved for anonymous requests. A worker starts only when a waiting request takes a
    worker slot. The server never queues a read without a waiting request.
  - The reserved slot runs a read only while at least one anonymous request waits for that read, so
    reads that only named readers wait for use the general slot alone. If the last anonymous request
    stops waiting for a read on the reserved slot while named readers still wait for it, the read
    moves to the general slot when that slot is free. When the general slot is busy, the server
    cancels the read, frees the reserved slot at once, and lets the named readers wait for the
    general slot within their own deadlines. A stopped worker holds no slot while it exits.
  - A request stops waiting for a read if its reader disconnects or its 15-second deadline runs out.
    When no request is left waiting for a read, the worker stops reading and the server discards the
    unfinished read.
- **Indexes:** After decoding a generation's export, the server builds an index, including the knots
  page's structure, for each view it serves: one generation, one revision of the authorization, and
  one set of projects. Readers who see the same projects share one index. Each index is built in its
  own worker without holding a loader slot.
  - Anonymous requests have 2 index places of their own for the `anyone` view: the current
    generation's index and the one replacing it or being replaced. No named reader's request ever
    takes an anonymous place.
  - Named readers' requests share 8 index places (`server.MaxViews`), counting cached, building, and
    pinned indexes. A named reader who sees no more than `anyone` serves from the same index object
    as anonymous requests, while occupying a named place for it.
  - While pinned by active or waiting requests, an index occupies a place in each pool that has
    requests pinning it, and releases a pool's place as soon as only the other pool's requests pin
    it. When the last request unpins an index, the index keeps the single place of that last
    request's pool. The server evicts only an index that no request is currently serving from.
  - When all 8 named places are full, named readers' requests wait while anonymous requests do not.
    An anonymous request for the current generation always gets the current `anyone` index without
    waiting on any named reader's request.
  - When no request remains waiting for an index that is still building, the server cancels the
    build. The cancelled build keeps its place until its worker exits, and no new request joins it,
    so at most 10 workers build indexes at once.
  - A request waiting for its view's index to build, or for a free place in its pool, waits among
    the 64 view-waiting places (`server.MaxLoadWaiting`, at most 48 for named readers under
    `server.MaxNamedWaiting`) and answers `503` once its 15-second deadline runs out.
- **Projects page:** `/-/projects` lists every project the reader may see, grouped under its group's
  `name`. Groups and their projects follow the export's order. Each group's name links to the
  group's page. Each project shows `<group>/<project>`, which links to its root tree at
  `source_tip`, and a `knots` link to its knots page. Below the list, an `all knots` link goes to
  `/-/knots`. When the reader may see no project, the page has no list and no `all knots` link. It
  says only "No project is readable here." and answers `200`. A group's page, `/<group>/`, shows the
  same project entries for that group alone. Its group heading does not link to itself.
- **Navigation:** Pages rendered from an export show a `projects` link to `/-/projects` and the
  freshness line. Pages rendered for a reader with a valid session also show `Sign out`. Every page
  of one project also has a project header. The header names the project as `<group>/<project>` and
  has two tabs: `source`, which links to the project's root tree at `source_tip`, and `knots`, which
  links to `/<group>/<project>/knots`. The tree, file, and history pages mark the `source` tab with
  `aria-current="page"`. The project's knots page and each of its knot pages mark the `knots` tab
  with `aria-current="page"`.
- **Knots pages:** `/-/knots` shows the knots across every project the reader may see, and
  `/<group>/<project>/knots` shows the knots of one project. A project's own knots page shows only
  that project's knots, ready changes, and knots in flight. Its knots' references into other
  projects render as on every other page (see **References into unpublished projects**). Both pages
  have the same four sections, in this order:
  1. **Waiting on you:** Always empty.
  2. **In flight:** The export's `in_flight` knots, showing who claims each knot and how long ago.
     Beside them, a card titled "Ready changes — order not assessed" lists the export's `changes`.
     Each change shows its handle, its active version's title, whether an integration request
     approves it, and the integrator's last decision.
  3. **Paths:** One card per knot whose children wait on one another, grouping those children into
     numbered stages. A child's stage is one after the latest stage of any sibling in its
     `blocked_by`, whether or not that sibling is done. Children with no blocker order between them
     share a stage. Abandoned children are left out.
  4. **Milestones:** Each root knot with the tree of knots under it, ordering children at each level
     by state. Knots that have no parent and are not roots appear under "Unfiled". A tree shows at
     most 32 levels of knots (`server.MaxPlanDepth`). If a knot on the 32nd level has children, its
     row notes that there is more on its page. Each knot appears once in a project's trees. A
     milestone's count includes every knot under it, at any depth.

  A knot whose `state` is `ready` is labeled "free to start". The legend defines this as an open,
  unclaimed, unblocked outcome or bug. The page's single inline script runs the milestone filters.
  Without the script, every knot shows and the trees still open and close.

- **Freshness:** Every page shows the export's `collected` time alongside when the policy was last
  checked (the authorization's `checked` time and its age when the request is served). A page is
  marked `stale` when that policy check is more than five minutes old (`server.StaleAfter`). Every
  pass sends an authorization, so a pass whose policy check is complete advances the policy check
  time even when no content changed. An incomplete check keeps the `checked` time of the last
  complete one. The `collected` time continues to show the age of the exported content.
- **Knot page:** A knot page shows the knot's type, status, state, and fields, the chain of parents
  above it, and links to the knots that block it, the knots it blocks, and its children. The parent
  chain starts at the project's knots page, names the nearest 32 parents (`server.MaxPlanDepth`),
  and marks any parents above them with `…`. The body and each comment render as escaped
  preformatted text. A comment with an `edited` timestamp is marked "edited" and shows its `edited`
  time and `edited_by`.
- **References into unpublished projects:** A page never shows the name of a project the reader may
  not see, or the text of a reference into one, whether the export omits that project or holds it
  for another reader. Every such reference is replaced with fixed text and no link:
  - A `blocked_by` entry or a `<project>:<id>` entry in `target` that names a knot in an unpublished
    project is shown as "a knot in an unpublished project".
  - A `target` that names only an unpublished project is shown as "an unpublished project". A
    `target` is always a project's name or `<project>:<id>`, never a bare knot ID in the knot's own
    graph, so a project whose name looks like a knot ID (such as `oc-1234567`) is still treated as a
    project and hidden the same way.
  - A `changes` link `valley:<project>/<change ID>` into an unpublished project is shown as "a
    change in an unpublished project".
  - `graduated_into` is the ID of an outcome or question in the knot's own graph, which the reader
    sees, and is shown as written.
  - Before looking up any project, the server checks that the entire reference value matches a shape
    its field allows. A value that fails this shape check — even one that begins with a visible
    project name, such as `app:site:oc-b000001` or `valley:app/site/secret` — names no project the
    reader may see and is shown as unpublished with none of its text: a `target` as "an unpublished
    project", a `blocked_by` entry, `waiting_on` entry, or `graduated_into` value as "a knot in an
    unpublished project", and a change link as "a change in an unpublished project". In the reader's
    copy of the knot, any such entry is removed from `waiting_on`, `cleared_by_ending`, `dangling`,
    and `unresolved`, and an entry removed from `waiting_on` counts as a hidden blocker.
  - On the knots page, a tree row's "waits on" chip lists the knots from `waiting_on` that the
    reader may see. When the knot also waits on knots the reader may not see (`waiting_on_hidden`,
    or a reference removed from `waiting_on`), the chip ends with "a knot in an unpublished project"
    once, regardless of how many hidden knots block it. A blocked knot with no blocker the reader
    may see shows "waits on a knot in an unpublished project" alone.

  A `blocked_by` entry that names a missing knot in a project the reader may see still shows its
  reference text. It is marked "not found in its graph" when its edge is `dangling`, and "not found"
  otherwise.

- **Source browser:** The server reads each generation's repositories by running `git` subprocesses
  through `export.Git` and `export.GitStream`. It passes `git` only verified object IDs, never text
  from the request.
  - A source route serves `<commit>` only when it is a full object ID with the same length as the
    project's `source_tip` and `export.Reachable` finds it reachable from `source_tip`. Anything
    else answers `404`, including an unreachable commit, a tree or blob ID, an abbreviated ID, a ref
    name such as `main`, and the first 40 hex digits of a SHA-256 commit.
  - The server resolves `<path>` from the commit's root tree one segment at a time with
    `git ls-tree` on tree object IDs, without `--long`. A path answers `404` if it is deeper than 64
    segments (`server.MaxDepth`) or if any segment is empty, `.`, `..`, or contains `/` or NUL. The
    directories along `<path>` share one 4 MiB budget of `git ls-tree` output (`server.MaxRead`),
    read up to the entry each segment names; a path whose entry lies past that 4 MiB budget answers
    `404`.
  - Every source link names the group and the project, a full commit ID, and a path.
  - The server streams `git` output through `export.GitStream` and reads at most 4 MiB of a
    directory listing or history page (`server.MaxRead`). Once `git` prints more than 4 MiB, the
    server stops `git` and waits for it to exit.
  - A directory page lists at most 1,000 entries (`server.MaxEntries`), directories first. If a
    directory's `git ls-tree` output exceeds 4 MiB, the page lists only the entries from the first 4
    MiB and notes that the listing is partial. Below the listing, the page shows the directory's
    README: `README.md`, `README`, or `README.txt` in that order, or else the first file named
    `readme` in any case with any extension.
  - A Markdown file, one whose name ends in `.md` or `.markdown` in any case, renders as a document,
    and so does a directory's Markdown README. Each heading has an `id` made by GitHub's rule and a
    self-link. A heading whose text gives an empty `id` by that rule, such as `# !!!`, has no `id`
    and no self-link. A document with at least four headings at levels 2 to 4 starts with a
    collapsible Contents list. A relative link goes to the target's page at the same commit, with
    its fragment kept. The file page links to `?plain=1`, which shows the file as plain text, as
    below, and links back to the rendered view. On any other file, `?plain=1` changes nothing.
  - A link in a document is written only for an `http` or `https` destination that names a host
    (`https://…`), a `mailto` destination, or a relative one. Any other destination renders as the
    link's text, such as `https://`, which names no host. So does any destination that holds a
    backslash, such as `http\x/../y`, whether the file writes the backslash as itself, as the escape
    `\\` or as the entity `&#92;`.
  - A rendered document is at most 2 MiB (`server.MaxShown`). A document that would be larger shows
    the blocks that fit, and the page notes that only its start is shown. In a document, block
    quotes and list items nest at most 32 deep (`markdown.MaxDepth`), and so do emphasis,
    strikethrough, links, images and autolinks within a block. Deeper, a quote's or an item's marker
    and emphasis's delimiters render as text, and a link, an image or an autolink renders as its
    text alone. A table has at most 64 columns (`markdown.MaxTableColumns`), and a document's tables
    hold at most 100,000 cells between them (`markdown.MaxTableCells`). Rows past that limit render
    as a paragraph.
  - A document holds at most 65,536 blocks (`markdown.MaxBlocks`), counting quotes, lists and list
    items. The line that would pass that limit, and the input after it, render as one block of
    preformatted text. A document's inline content takes at most 262,144 nodes
    (`markdown.MaxInlineNodes`): one for each run of text, code span, line break, run of `*`, `_` or
    `~`, bracket and autolink, and one for each emphasis or link they make. The block that passes
    that limit, and every block after it, renders as its escaped text alone. Within a block, at most
    4,096 `[` or `![` wait for their `]`, and a `[` past that is text. A link label holds at most
    999 characters. A render looks up at most 4 MiB of labels, and a reference past that renders as
    text. One render allocates less than 128 MiB.
  - A blob route whose path names a directory redirects (302) to the tree route at the same commit
    and path. A tree route whose path names a file redirects (302) to the blob route.
  - A file page shows the file as escaped text with numbered lines, each with an anchor `#L<n>`. It
    shows at most 10,000 lines (`server.MaxLines`). It stops at the line that would take the escaped
    text and row markup past 2 MiB (`server.MaxShown`). When the file is longer, the page says "The
    page stops at line `<n>` of `<total>`." A README shows at most 10,000 lines and 2 MiB of escaped
    text, and notes when it is shown in part.
  - A file larger than 1 MiB (`server.MaxFile`) is not read. A file that contains a NUL byte or is
    not valid UTF-8 is not shown, and the page says it is binary. A symbolic link shows its target
    path and is not followed. A submodule is listed with its commit ID and has no link.
  - A log page shows the first 1 KiB of each commit's subject and author name. If a page's commits
    exceed 4 MiB of `git log` output, the page ends at the commit cut off by the 4 MiB bound,
    showing as much of that commit as was read. The page notes that it ends early and links to the
    older commits after it.
  - A log page lists commits in `git log --date-order`, which always places a child before its
    parents. Each page asks `git` for 50 commits, regardless of how far back in history the page
    starts. Its "Older" link points to the same route with `?from=` naming the frontier of remaining
    commits: the retained parents of the commits shown on the page, plus the commits the page
    started from, minus the commits shown on the page (see
    [A source request's git work](./architecture.md#a-source-requests-git-work)). A commit's
    retained parents are its first 128 parents. While every page leaves at most 64 commits in that
    frontier, following "Older" from the first page visits once every commit reached through
    retained parents, including across merges.
  - The `from` query parameter takes a single value of 1 to 64 full commit IDs
    (`server.MaxFrontier`), separated by commas, in ascending order, each appearing once. Each
    commit in `from` must be reachable from `<commit>`. Any other `from` value answers `404`. Every
    page after the first includes a "Newest" link back to the first page of that history.
  - When a page leaves more than 64 commits to show, its "Older" link starts from the first 64 in
    ascending order. Below the commit list, the page notes how many lines of history continue and
    links each remaining commit by its short ID to `?from=<id>` for that single commit. Together,
    "Older" and those individual links reach every older commit along retained parents, though two
    of those branches may later visit the same ancestor.
  - A page leaves at most 192 commits to show (`server.MaxLeftToShow`), so it renders at most 128
    individual branch links in addition to "Older". Before adding a commit that would push the
    frontier past 192 commits, the page stops early and notes why. Every page shows at least its
    first commit, which leaves at most 63 other starting commits plus 128 parents.
  - A page retains at most the first 128 parents of any commit for older pages
    (`server.MaxParents`). A merge with more than 128 parents still renders, with a note on that
    commit stating that older pages follow only its first 128 parents. `git log` still walks every
    parent, so a commit reachable only through later parents may appear on the same page. Commits
    reachable only through later parents may be omitted from older pages.
- **Source archives:** `/<group>/<project>/source/archive/<commit>.tar.gz` serves the tree of
  `<commit>` as a gzipped tar archive (see [Source archives](./architecture.md#source-archives)).
  Every directory page links to its commit's archive as "Download .tar.gz".
  - Every entry in the archive is under one top-level directory, `<project>-<12 hex digits>/`, named
    from the project's web `name` and the first 12 hex digits of `<commit>`.
  - The archive is `<commit>`'s tree byte for byte. The server does not apply the `export-ignore` or
    `export-subst` attributes, or any other attribute. It holds every file in the tree, including
    binary files and files larger than the 1 MiB a file page shows (`server.MaxFile`).
  - `<commit>` follows the rule of every source route: a full object ID of the project's object
    format that `source_tip` reaches. An abbreviated ID, a ref name, an unreachable commit, a last
    segment without `.tar.gz`, or any further path segment answers `404`.
  - `/<group>/<project>/source/archive/main.tar.gz` answers with a `302` redirect to
    `/<group>/<project>/source/archive/<source_tip>.tar.gz` and the same headers as
    `/<group>/<project>/source/`. `main` is the only name the route accepts in place of a commit ID;
    `HEAD`, any other ref name, or an abbreviated ID answers `404`. The redirect takes no `git`
    slot. A project the reader may not see answers `404`.
  - The server writes the tar in Go from `git ls-tree -r -t -l -z` and one `git cat-file --batch`.
    Entries follow the tree's order, each directory before what it holds. A file has mode `0644`, or
    `0755` for git mode `100755`. A symbolic link (`120000`) is a tar symbolic link to its content
    in git, and is never followed. A submodule (`160000`) is an empty directory. Every entry has the
    commit's committer time, uid and gid 0, and empty user and group names. Go's tar writer chooses
    USTAR or PAX for each header, whichever the header needs.
  - A symbolic link whose target is longer than 4,096 bytes, or holds a NUL byte, makes the archive
    answer `500`.
  - The server compresses the tar with Go's `compress/gzip` at a fixed level, with an empty file
    name and zero modification time in the gzip header. A commit's archive has the same bytes on
    every request to the same build under the same web name, whatever the time, the repository's
    refs, git configuration, or attributes.
  - The response carries `Content-Type: application/gzip` and
    `Content-Disposition: attachment; filename="<project>-<12 hex digits>.tar.gz"`, in addition to
    every header listed under **Rendering and headers** (including
    `Cache-Control: private, no-store`).
  - Before it reads any file, the server refuses an archive whose files add up to more than 32 MiB
    (`server.MaxArchiveInput`), whose tree holds more than 10,000 entries
    (`server.MaxArchiveEntries`), or whose listing is longer than 4 MiB (`server.MaxRead`). A
    refused archive answers `500` with the "Page too large" page.
  - The server streams the files through tar and gzip into the response budget within the 5-second
    `git` slot timeout, and writes the response once the archive is complete. A compressed archive
    is at most 8 MiB (`server.MaxResponse`); a larger one answers `500` with the "Page too large"
    page.
- **Time:** Every request has a 15-second deadline from when it arrives, covering waiting for its
  view, its `git` slot and a rendering slot, running `git` commands, and rendering the page. A
  request that exceeds 15 seconds answers `503` with `Retry-After: 5`. Within that deadline, a
  source request may hold its `git` slot for at most 5 seconds from when it takes it, covering all
  of its `git` commands. If 5 seconds pass while the request still holds its `git` slot, the server
  logs the timeout and answers `503` with `Retry-After: 5`.
- **Admission:** The server bounds how many requests may run `git` or wait at once. Every admission
  check runs before the request opens a generation.
  - A tree, file, log, or archive request that reads a repository for a project the reader may see
    needs a `git` slot. At most 8 such requests hold a `git` slot at once (`server.MaxGit`), and at
    most 16 more wait in a first-in-first-out queue (`server.MaxWaiting`). A request takes its slot
    only after its route is resolved through its view's index. Redirects (including
    `/<group>/<project>/source/archive/main.tar.gz`, aliases, and former names), paths that a source
    route refuses, and paths of hidden or nonexistent projects are answered from the index alone and
    take no `git` slot. When all 8 slots and 16 waiting places are full, a request that needs a slot
    answers `503` immediately with `Retry-After: 5`.
  - A source request releases its `git` slot before rendering HTML, and every request releases its
    generation before writing the response to the client (see
    [Slow readers](./architecture.md#slow-readers)).
  - At most 2 source requests render Markdown at once (`server.MaxRendering`). A request waits for a
    rendering slot while it still holds its `git` slot, within the same 5 seconds, and releases the
    `git` slot once it has one. Rendering stops when the request's 15 seconds run out.
  - Before opening a generation, any request whose generation is not yet decoded must wait for the
    read, and any request whose view has no ready index must wait for the index build or for a place
    in its pool. At most 64 requests wait for their views at once (`server.MaxLoadWaiting`).
  - Named readers' requests take at most 48 of those 64 waiting places (`server.MaxNamedWaiting`).
    Anonymous requests may take any of the 64, leaving at least 16 places for anonymous requests
    regardless of how many named readers wait.
  - A request that finds no waiting place it may take answers `503` immediately with
    `Retry-After: 5`: when all 64 places are full for an anonymous request, or when 48 named places
    or all 64 places are full for a named reader's request.
  - Every other limit is shared across all readers and does not grow with the number of readers:
    `git` slots, rendering slots, the response budget and its large-response cap, the 8 MiB response
    limit, and the archive limits.
- **Response size and memory:** Every page is rendered in full before the server writes the
  response.
  - A page or an archive is at most 8 MiB (`server.MaxResponse`) on any route. A response that
    exceeds 8 MiB stops at that bound. The server logs the failure and answers `500` with a short
    page titled "Page too large".
  - The server holds at most 64 MiB of rendered responses at once (`server.MaxBuffered`). A response
    claims this budget in 64 KiB chunks as it renders and releases them once the response has been
    written. A slow reader holds its response's share of the budget until the write finishes.
    `valley-web` stops writing a response 60 seconds after reading the request's headers.
  - Responses larger than 256 KiB (`server.SmallPage`) may hold at most 48 MiB of the 64 MiB budget
    between them (`server.MaxLarge`). Once a response grows past 256 KiB, its entire size—including
    the first 256 KiB—counts against that 48 MiB cap, leaving at least 16 MiB of the budget for
    responses of 256 KiB or smaller (see [Slow readers](./architecture.md#slow-readers)).
  - A request whose page needs more memory than remains in the budget answers `503` with
    `Retry-After: 5`.
  - The "Busy" (`503`), "Page too large" (`500`) and "Not found" (`404`) pages are rendered once
    when the server starts. They show no export data and take none of the 64 MiB budget.
- **Access:** Every project route checks that the request's reader may see the project (see **One
  project-view filter**). Every `404` serves the same page, byte for byte, whether the project is
  hidden or missing, the knot or path does not exist, or the commit is not served.
- **Not found:** The `404` page is titled "Not found" and shows a box of preformatted text in the
  server's stylesheet. Its last line, "Return to the source", links to `/`. The page omits
  navigation, the export age, and the site name:

  ```text
  ╔═════════════════════════════════════╗
  ║                                     ║
  ║   THE WAY THAT CAN BE FOUND         ║
  ║   IS NOT THE ETERNAL WAY            ║
  ║                                     ║
  ║   The page you seek exists          ║
  ║   only in non-existence.            ║
  ║                                     ║
  ║   Return to the source              ║
  ║                                     ║
  ╚═════════════════════════════════════╝
  ```

- **Rendering and headers:** Pages are rendered on the server with Go's `html/template`, which
  escapes every value from the export or a repository. The stylesheet, the knots pages' script and
  the reader pages' script are embedded in the binary and inlined into the page; nothing else is
  loaded. No page serves a repository file as raw content; raw repository files are served only
  inside a source archive, which is gzipped and sent as an attachment. Every response, including
  redirects, error pages, `HEAD` responses and archives, carries these headers:
  - On `/-/knots` and on every path of the shape `/<group>/<project>/knots`, whether or not the
    reader may see the project:
    `Content-Security-Policy: default-src 'self'; script-src 'sha256-<script hash>'; style-src 'sha256-<stylesheet hash>'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`
  - On `/-/redeem` and `/-/logout`, with `--origin`:
    `Content-Security-Policy: default-src 'self'; script-src 'sha256-<reader script hash>'; style-src 'sha256-<stylesheet hash>'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`
  - On every other path:
    `Content-Security-Policy: default-src 'self'; script-src 'none'; style-src 'sha256-<stylesheet hash>'; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`
  - `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`,
    `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin`,
    `Cache-Control: private, no-store`, and `Vary: Cookie`.

  No response carries an `ETag` or a `Last-Modified`, and the server never answers `304`.

- **Errors:** When the server cannot read the export or a repository, it logs the error on `stderr`
  and answers `500` with a generic error page that gives no detail. A request that runs out of time
  answers `503`. The timeout is logged when time runs out while the request waits for its export to
  be read, runs `git`, or renders the page. The server does not log a request refused at admission,
  a request whose time runs out while waiting for a `git` slot, or a request refused because the 64
  MiB response budget is full.

#### Reader sessions

A reader signs in by opening a read link issued on the valley host. When started with `--origin`,
`valley-web` redeems the link once into a session cookie for the link's principal (`implemented`,
[`web/server/reader.go`](../web/server/reader.go), [`web/readerstate/`](../web/readerstate/)). A
signed-in session sees the projects that the stored authorization lets `anyone` read, together with
those it lets the session's principal read (`implemented`,
[`web/server/plan.go`](../web/server/plan.go)).

```text
https://example.org/-/redeem#lk-0123456789abcdef.<secret>
```

- **The redeem page, `/-/redeem`:** `GET` and `HEAD` render this page whether or not an export is
  published. On load, its script copies the URL fragment after `#` into memory and clears the
  fragment from the address bar with `history.replaceState`. It sends nothing until the reader
  clicks. Without a valid session, the page shows **Continue as reader**. With a valid session, it
  shows **Sign out and continue with this link**, which posts to `/-/logout` and then to
  `/-/redeem`. Clicking the button sends one attempt and disables the button while the request is in
  flight. On `204`, the browser navigates to `/`.
  - **An unknown outcome:** If the response never arrives, or has a status other than `204`, `403`,
    or `409`, the page cannot tell whether the server redeemed the link. It keeps the link in
    memory, explains that the link may already be used and that a refused retry requires a new link,
    and re-enables the button so the reader can retry.
  - **A retry:** After an unknown outcome, the next click first reads `GET /-/session`. If the
    browser holds a session for this link, the earlier attempt succeeded, and the page navigates to
    `/` without sending another `POST`. If the browser holds no session, the retry skips
    `POST /-/logout` and posts only to `/-/redeem`, so it never ends a session that the earlier
    attempt started. If the browser holds a session from a different link, the retry signs that
    session out before redeeming this link.
- **The logout page, `/-/logout`:** For a reader with a valid session, every page with navigation
  links to `/-/logout`, and `/-/logout` shows a **Sign out** button. If the response to **Sign out**
  never arrives or is not `204`, the page reports that it cannot tell whether the reader was signed
  out and lets the reader retry. Retrying is safe because `POST /-/logout` without a valid session
  also answers `204`.
- **The session endpoint, `/-/session`:** `GET` and `HEAD` answer `200` with `application/json`.
  `HEAD` has no body. The body of a `GET` response is `{"link":"lk-0123456789abcdef"}` with the
  credential ID of the request's valid session, or `{"link":""}` when the request carries no valid
  session. The credential ID carries no secret and cannot redeem a link. Like every other `GET` or
  `HEAD` response, `/-/session` renews a valid session's cookie.
- **Redemption:** `POST /-/redeem` takes `{"credential":"<id>.<secret>"}`. The `credential` field is
  required and must be a string; `{}`, `null`, or any other value violates the `POST` contract below
  and answers `403` with `This request is refused.`
  - `204` with `Set-Cookie`: the server consumes the link and starts its session in one durable
    transaction.
  - `403` with `This link cannot be used. Request another link.`: the credential is malformed,
    unknown, revoked, already redeemed, or has the wrong secret. All of these cases return the same
    response.
  - `409`: the request already carries a valid session. The link is not consumed.
  - `503`: the browser state is unavailable, adding the redemption would exceed the 32 MiB state
    limit, or the request's 15-second deadline expired before the transaction began writing
    `state.new`; in the latter two cases the link is not consumed.
- **Logout:** `POST /-/logout` takes `{}`.
  - `204` with an empty `Set-Cookie` (`Max-Age=0`): the server removes the session's token hash from
    the browser state while keeping the link marked as redeemed. A request without a valid session
    also answers `204` and clears the cookie.
  - `503`: the browser state is unavailable, or the request's 15-second deadline expired before the
    transaction began writing `state.new` (leaving the session active).
- **Every reader `POST`:** A `POST` to `/-/redeem` or `/-/logout` must carry:
  - one `Origin` header, equal to `--origin`;
  - one `Content-Type` header, `application/json` (optionally with `charset=utf-8` in any case, and
    no other parameters);
  - one `X-Valley-Reader` header, equal to `1`;
  - no `Content-Encoding` header and no URL query (including a bare `?`); and
  - a body of at most 1 KiB containing a single JSON object with exact key names, no duplicate or
    unknown keys, and no trailing data. Any `POST` that fails these checks answers `403` with
    `This request is refused.` Responses never carry CORS headers.
- **The link:** `<id>` is `lk-` followed by 16 lowercase hex digits. `<secret>` is 32 bytes in
  canonical unpadded base64url. The server compares the SHA-256 of the decoded secret with the
  binding's verifier in constant time.
- **The cookie:**
  `Set-Cookie: __Host-valley-reader=<token>; Secure; HttpOnly; Path=/; SameSite=Lax; Max-Age=2592000`.
  `<token>` is `<id>.<random>`, where `<random>` is 32 bytes from `crypto/rand` in canonical
  unpadded base64url. The browser state stores only the SHA-256 of the full token. Logout sets the
  same cookie with an empty value and `Max-Age=0`.
- **Sessions:** A token is valid while the browser state holds its hash and the stored authorization
  binds its link to the principal and verifier under which the link was redeemed. A request that
  carries the cookie more than once, or carries a malformed, unknown, signed-out, or revoked token,
  is served as `anyone` without renewing the cookie. A request that carries the cookie while the
  browser state is unavailable answers `503`. A request without the cookie is always served as
  `anyone`.
- **Renewal:** Every `GET` and `HEAD` response for a valid session, including `404` and error pages,
  sends `Set-Cookie` again with `Max-Age=2592000` after the final check confirms the session is
  still valid. If the request's 15-second deadline has expired by the final check, the server
  answers `503` without `Set-Cookie`. Renewal extends how long the browser keeps the cookie; the
  server stores no expiry timestamp.
- **The final check before writing headers:** After rendering a `GET` or `HEAD` response, the server
  re-checks both the stored authorization and the request's session before writing headers. If
  either changed while the page was rendering, the server discards the rendered response and renders
  again, up to three renders in total.

The browser state lives in `browser/` beside the store's descriptor:

| File         | Purpose                                                                  |
| :----------- | :----------------------------------------------------------------------- |
| `owner.lock` | `flock(2)` lock held by the single `valley-web` process for its lifetime |
| `lock`       | `flock(2)` lock held during each state transaction                       |
| `state`      | Committed state file (`the-valley/web-reader-state/v1`)                  |
| `state.new`  | Temporary file written during a transaction and removed on startup       |

```text
the-valley/web-reader-state/v1
link lk-0123456789abcdef alice <verifier> <SHA-256 of the session token, or ->
```

- **Records:** `state` contains one `link` line per redeemed link, sorted by credential ID. Each
  line records the credential ID, principal, and verifier under which the link was redeemed,
  followed by the lowercase hex SHA-256 of the active session token or `-` after logout. Link
  records are never deleted.
- **Limits:** `state` is at most 32 MiB (`readerstate.MaxState`). A redemption that would exceed 32
  MiB answers `503` and leaves the link unconsumed.
- **Modes:** Every file in `browser/` has mode `0600`. `valley-web` refuses symbolic links,
  non-regular files, and any `state` file that grants group or other permissions.

---

## CUE configuration schemas

Seven CUE schemas under `schema/` validate host declarations, verification policies, read policies,
attestation statements, identity registries, knowledge/plan nodes, and bus events. What an instance
writes in its CUE files is a `deployment choice`; the schema constraints below are `implemented`.

### Host configuration (`schema/valley.cue`)

[`schema/valley.cue`](../schema/valley.cue) (`package valley`) defines `#Host`, the declaration of
projects, the groups they belong to, ref protection, ref grants, mirrors, and offsite backup for a
valley host.

```sh
cue vet -c schema/valley.cue valley.cue
```

| Definition / field                             | Type / default                                 | Rules                                                                                                                                                                                                                                                                                                                 |
| :--------------------------------------------- | :--------------------------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `projects.<name>` (`#Project`)                 | `[=~"^[a-zA-Z0-9][a-zA-Z0-9._-]*$"]: #Project` | Top-level map of hosted projects, keyed by each project's identifier. Only `projects`, `groups` and `backup` are permitted at top level.                                                                                                                                                                              |
| `projects.<name>.git.enable`                   | `bool \| *true`                                | Whether the host serves `<name>.git`. Disabling leaves existing data on disk untouched.                                                                                                                                                                                                                               |
| `projects.<name>.mirrors`                      | `[...string] \| *[]`                           | Push-mirror URLs receiving `refs/heads/main` and `refs/tags/*` when the declaration is activated and on every update. A failed push is retried. Its line in `valley-publish@<name>`'s journal (shown by `valley telemetry read --source mirrors --logs`) ends with the mirror's or connection's reason.               |
| `projects.<name>.protection` (`#Protection`)   | optional                                       | When omitted, no refs in `<name>` are protected. When present: `refs` (`[#RefPattern, ...#RefPattern] \| *["refs/heads/main"]`, where `#RefPattern` is `=~"^refs/[^ ~^:?\\\\[]+$"`) and `writers` (`[...#PrincipalName] \| *[]`).                                                                                     |
| `projects.<name>.grants.<grant>` (`#RefGrant`) | `[#GrantName]: #RefGrant`                      | Opens ref patterns outside `refs/heads/`, `refs/replace/`, `refs/notes/`, and `refs/the-valley/`, or the exact ref `refs/the-valley/flow/data` (`#GrantPattern`: `(#RefPattern & !~"^refs/(heads\|replace\|notes\|the-valley)/") \| "refs/the-valley/flow/data"`), to `writers: [#PrincipalName, ...#PrincipalName]`. |
| `projects.<name>.retainChangeRecords`          | `bool \| *false`                               | When `true`, `valleyhook` refuses every push that deletes one of the project's change records, whoever pushes it; the record's other rules are unchanged. Retained records count toward the most change records a repository holds (see [Push-wide bounds](#push-wide-bounds)), and nothing removes them.             |
| `projects.<name>.group`                        | optional `#GroupID`                            | The identifier of the project's group, which `groups` must declare. A project in no group has no web URL.                                                                                                                                                                                                             |
| `projects.<name>.name`                         | `#ProjectName \| *<name>`                      | The project's web name, used as the second segment of its web URLs (`/<group name>/<web name>/…`). It defaults to `<name>` and is constrained to `#WebName` when `group` is set. Setting `name` to another value requires `group`.                                                                                    |
| `projects.<name>.formerNames`                  | `[...#WebName] \| *[]`                         | Former web names within the group: `/<group name>/<former>/…` redirects to `/<group name>/<web name>/…`. A nonempty `formerNames` requires `group`.                                                                                                                                                                   |
| `projects.<name>.aliases`                      | `[...#WebName] \| *[]`                         | Short aliases: `/<alias>/…` redirects to `/<group name>/<web name>/…`. A nonempty `aliases` requires `group`.                                                                                                                                                                                                         |
| `groups.<id>` (`#Group`)                       | `[#GroupID]: #Group`                           | Top-level map of groups, keyed by each group's permanent identifier. `#GroupID` and `#WebName` match `=~"^[a-zA-Z0-9][a-zA-Z0-9._-]*$"` with at most 64 runes.                                                                                                                                                        |
| `groups.<id>.name`                             | `#WebName`                                     | The group's web name, used as the first segment of its projects' web URLs.                                                                                                                                                                                                                                            |
| `groups.<id>.aliases`                          | `[...#WebName] \| *[]`                         | Additional first-segment names that redirect to the same path under `name`.                                                                                                                                                                                                                                           |
| `backup` (`#Backup`)                           | optional                                       | Host-level backup policy: `enable` (`bool \| *true`), `target` (`"restic-sftp"`), `cadence` (`"nightly"`), `retention` (`{ daily: int & >0 \| *7, weekly: int & >0 \| *4, monthly: int & >0 \| *6 }`).                                                                                                                |

`cue vet` refuses a project whose `group` is undeclared in `groups`, or a project without a `group`
that sets a custom `name`, a nonempty `formerNames`, or a nonempty `aliases`. It refuses any two
group names, group aliases, or project aliases that match ignoring ASCII case, including a group
alias that matches the group's own `name`. Within each group, it refuses any two project web names
or former names that match ignoring ASCII case. Projects in different groups may share a web name.
Each check evaluates a hidden field (`_groupless`, `_firstSegments`, or `_secondSegments`), which
appears in the CUE error on failure (see
[Groups and web URLs](./architecture.md#groups-and-web-urls)).

A former name redirects only while it remains in `formerNames`. Removing it frees the name within
that group: while no project claims it, `/<group name>/<former>/…` answers `404`, and if another
exported project in the group that is visible to the reader later takes it as its `name` or in
`formerNames`, those URLs resolve to that project.

### Verification policy (`schema/verification.cue`)

[`schema/verification.cue`](../schema/verification.cue) (`package verification`) defines `#Policy`
and composes the instance `floor`, optional project-type `templates`, and the `project` layer into
`policy: floor & templates[type] & project`.

```sh
cue vet -c schema/verification.cue policy/instance/*.cue policy/project/*.cue
```

| Definition / field                     | Type / default                                    | Rules                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| :------------------------------------- | :------------------------------------------------ | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Top-level fields                       | `floor`, `templates`, `type`, `project`, `policy` | `floor: #Policy`, `templates: [#Name]: #Policy` (with `templates: none: {}` built in), `type: #Name \| *"none"`, `project: #Policy`, and derived `policy: floor & templates[type] & project` (`#Name` is `=~"^[a-z0-9][a-z0-9-]*$"`).                                                                                                                                                                                                                                                                                                                                                                                                |
| `#Policy.checks.<name>` (`#Check`)     | `[#Name]: #Check`                                 | Check catalogue. Every check required or followed by any class, or required by `unclassified`, in the composed `policy` must be defined in `policy.checks`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `#Check`                               | `runner: "nix" \| "command"`                      | When `runner == "nix"`: requires `attribute: #Name`, forbids `command` and `validity`. When `runner == "command"`: requires `command: =~"^[^\\x00-\\x1f\\x7f]+$"`, forbids `attribute`, and accepts optional `validity?: =~"^[1-9][0-9]*(s\|m\|h\|d)$"` (`#Duration`). Both accept `cost: *"quick" \| "slow"`.                                                                                                                                                                                                                                                                                                                       |
| `#Policy.classes.<class>` (`#Class`)   | `[#Name]: #Class`                                 | Path classes: `paths` (`[#Pattern]: bool`, where `#Pattern` is relative to repo root with no leading `/`, `..` segment, or control characters), `requires` (`[#Name]: bool`), `follows` (optional `[#Name]: bool`: checks due on `main` after a landing that touches the class, which gate nothing and which the host's check worker runs on `main`; a check a matched class requires stays required), and `carry` (`["same-class" \| "exact"]: bool`, resolving to strictest of `exact`, `same-class`, or default `same-paths`). Concrete `true` in `floor` is mandatory; `bool \| *true` in `templates` is an overridable default. |
| `#Policy.unclassified`                 | `[#Name]: bool` (`#Requires`)                     | Checks required when a changed path matches no class in `policy.classes`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `#Policy.restack.maxAutomaticVersions` | `int & >=1 \| *64`                                | Cap on the versions of one change uploaded by the principal `valley-restacker` is configured to push as (`valley-restacker` holds any change that has reached this count).                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `#Policy.approval.hardware`            | optional `bool`                                   | Whether an approval must be signed with a hardware key. Left out, it is not required. See [Requiring a hardware approval key](#requiring-a-hardware-approval-key-approvalhardware).                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `#Policy.approval.required`            | optional `bool`                                   | Records whether policy requires a change to carry a signed approval to land. The composed policy reader reads it, and no landing decision does. Left out, it records no requirement. See [Recording an approval requirement](#recording-an-approval-requirement-approvalrequired).                                                                                                                                                                                                                                                                                                                                                   |

#### Requiring a hardware approval key (`approval.hardware`)

The floor writes this to require that approvals be signed with a hardware key:

```cue
floor: approval: hardware: true
```

A hardware key is an approval key that the identity registry enrolled with proof that the key is
held on a device and that every signature takes a touch. The identity compiler lists those keys in
`approval-signers-hardware` ([Approval signers files](#approval-signers-files)).

- **What it decides.** It decides which keys may sign an approval. It does not decide whether a
  change needs an approval.
- **Left out.** Any enrolled approval key may sign. A policy that leaves the field out exports no
  `approval` field, so the field adds nothing to its policy digest.
- **The floor** writes `true`, and no project can remove it. A project that writes `hardware: false`
  makes the policy fail to compose, and `cue vet` names `policy.approval.hardware`. A project cannot
  edit the floor either: the integrator reads the floor from the instance repository or a host
  directory, never from the project's tree ([Policy](./architecture.md#policy)).
- **A template** may write `bool | *true`. That is a default, and a project may turn it off with
  `false`.
- **A project** may write `true`, which requires a hardware key even where the floor does not.
- **A floor's `false`** would stop every project from writing `true`. A floor writes `true` or
  leaves the field out.
- **Unknown fields and other types** are refused: `approval` holds only `hardware` and `required`,
  and each is a boolean. A document may reopen a schema definition to add a field, such as
  `Hardware` beside `hardware`. The Go reader refuses any composed policy with a field the schema
  does not give it, a key that appears twice in one object, or a value of the wrong type.

The schema rule and its Go reader, `HardwareApproval` in
[`composed/composed.go`](../composed/composed.go), are `implemented`. Nothing acts on the value.
Enrolling hardware keys in the identity registry is `implemented`: the compiler verifies each key's
attestation and writes `approval-signers-hardware`. The approval gate that would check approvals
against that file alone is `not built`. Whether a floor writes the field is a `deployment choice`.

#### Recording an approval requirement (`approval.required`)

`approval.required` records whether policy requires a change to carry a signed approval to land. The
composed policy reader reads it, as `RequiredApproval` in
[`composed/composed.go`](../composed/composed.go) (`implemented`). No landing decision reads it, so
nothing enforces it (`not built`). A floor records the requirement with:

```cue
floor: approval: required: true
```

- **Layers.** It composes as `approval.hardware` does: the floor's `true` cannot be removed, and a
  project writing `required: false` against it makes the policy fail to compose, naming
  `policy.approval.required`. A template may write `bool | *true`, a default a project may turn off.
  A project may always write `true`.
- **Left out**, the policy records no requirement, and the field is absent from the export and adds
  nothing to the policy digest: a policy writing neither `approval` field exports no `approval`
  object.
- **Written out**, the field is in the export, `false` included. A policy writing `required: false`
  records no requirement, and digests differently from the same policy leaving the field out.

The schema rule is `implemented`. Whether a floor writes the field is a `deployment choice`.

The schema travels with the tools: `valley`, the integrator, the check worker and the restacker each
compose under their own packaged copy. A tool with an older schema refuses a policy that writes an
`approval` field it does not know, and derives no checks for it. Deploy the tools before a policy
writes either field.

### Read policy (`schema/read.cue`)

[`schema/read.cue`](../schema/read.cue) (`package read`) defines a project's consent to read access,
stored in `policy/read/*.cue` on the project's `main`. `readaccess` evaluates two consents: this
policy and a read grant in the instance's identity registry
([Identity registry](#identity-registry-schemaidentitycue)). A principal is authorized in
`readaccess` only when both consents match. `valley-web-publish` exports every project with an
authorized reader, and its authorization names each project's readers. When started with `--origin`,
`valley-web` serves a request that carries a valid session cookie as that session's principal, and
serves every other request as `anyone`.

```cue
// policy/read/read.cue in app
package read

project:  "app"
identity: "9da6809f038df92138c131cd16bed76d"
readers: {
	anyone:   true
	operator: true
}
```

```cue
// identity/registry.cue in the instance repository, in part
boundaries: web: {kind: "edge-read", destination: "example.org"}
principals: operator: grants: read: {boundary: "web", projects: "all"}
anyone: grants: read: {boundary: "web", projects: app: "9da6809f038df92138c131cd16bed76d"}
```

```sh
cue vet -c schema/read.cue policy/read/*.cue
```

| Field            | Type                               | Rules                                                                                                                                                       |
| :--------------- | :--------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `project`        | `#ProjectName`                     | Required. The project the policy is for: the name the instance lists it under, by the project-name rule, at most 64 characters.                             |
| `identity`       | `#Identity` (`=~"^[0-9a-f]{32}$"`) | Required. The project's publication identity: 32 random lowercase hex digits, chosen when the policy is first written and never changed.                    |
| `readers`        | `close({[#Principal]: true})`      | Required. The set of principals the project lets read it, by the principal-name rule. `{}` lets no one read. A key that is not a principal name is refused. |
| Top-level fields | `project`, `identity`, `readers`   | Any other top-level field conflicts with a sentinel string and fails vet, naming the field.                                                                 |

- **Two consents:** `readaccess` authorizes a principal for a project at a destination when the
  project's `readers` names that principal and a read grant for that principal at an `edge-read`
  boundary for that destination covers the project. A grant covers a project when its `projects` is
  `"all"`, or when it maps the project's name to the `identity` declared in the project's
  `policy/read`. Authorization for any principal, `anyone` or a named principal, causes
  `valley-web-publish` to export a project that the host declaration places in a group. A missing or
  invalid policy or registry consents to nothing.
- **`anyone`:** `anyone` represents a reader who presents no credential. A project is public at a
  destination when both consents authorize `anyone` there.
- **Named principals and the operator:** The schema and `readaccess` evaluate every named principal
  the same way, including the operator: the project's `readers` must name the principal and an
  instance grant must cover the project. A project a named principal may read reaches the edge with
  that principal in its authorization, and a reader signed in with that principal's read link reads
  it there (`implemented`; see [Reader sessions](#reader-sessions)). The starter policy for a new
  project,
  [`examples/policy/read/new-project/read.cue`](../examples/policy/read/new-project/read.cue), names
  only `operator`; copying it is a `deployment choice`. `valley-read-coverage` reports which
  projects lack either consent for a given principal (see the host helpers in the
  [CLI reference](#cli-reference)).
- **Identity:** A grant that names a specific project binds both its name and its `identity`. If a
  new project reuses an old project's name with a new identity, grants for the old identity do not
  cover it. A policy whose `project` field does not match the repository it was read from is
  invalid.
- **Redeclared definitions:** In CUE, a policy file can redeclare a schema definition, and
  unification can reopen a closed struct. `readers` is closed with `close()`, which a redeclaration
  cannot reopen. The Go reader in `readaccess` decodes the exported JSON with `exactjson`, which
  refuses a key that is not one of the schema's fields spelled exactly, and then checks the project
  name, identity, and reader names again.
- **Beside the verification policy:** `policy/read/` sits beside `policy/instance/` and
  `policy/project/`. Those two directories are verification-policy layers, whose top level
  `schema/verification.cue` closes to its own fields.
- **the-valley's own:** [`policy/read/read.cue`](../policy/read/read.cue) declares this repository's
  project consent for `anyone` and `operator` (`deployment choice`). Publishing or authorizing read
  at an edge still requires a matching `edge-read` grant in the hosting instance's identity
  registry.

### Attestation statement (`schema/attestation.cue`)

[`schema/attestation.cue`](../schema/attestation.cue) (`package attestation`) validates the JSON
representation of `the-valley/attestation/v1` statements before rendering or during `attest verify`.

```sh
cue vet -c schema/attestation.cue statement.json
```

- **Top-level fields:** `statementType: "the-valley/attestation/v1"`, `subject: #Subject`
  (`primary: "valley-tree-v1"`, `digest: #DigestSet`), `predicateType: #PredicateType`, `predicate`
  (`#PureCheck`, `#EffectfulCheck`, or `#Transfer` selected by `predicateType`), and optional
  `provenance?: #Provenance`.
- **Definitions:**
  - `#DigestSet`: `"valley-tree-v1"?`, `"valley-inputs-v1"?`, `sha256?` (`=~"^[0-9a-f]{64}$"`),
    `"git-sha1"?` (`=~"^[0-9a-f]{40}$"`), `"git-sha256"?` (`=~"^[0-9a-f]{64}$"`).
  - `#Line`: `=~"^[^\\x00-\\x1f\\x7f]+$"`; `#Name`: `=~"^[a-z0-9][a-z0-9-]*$"`; `#KeySegment`:
    `=~"^[A-Za-z][A-Za-z0-9-]*$"`.
  - `#CheckRun`: `name: #Name` and `runner: "nix" | "command"`. When `runner == "nix"`, requires
    `attribute: #Name` and forbids `command`. When `runner == "command"`, requires `command: #Line`
    and forbids `attribute`.
  - `#Result`: `"passed" | "failed"`; `#CheckTransfer`: `rule: "closure" | "untouched" | "unmoved"`.
  - `#Provenance`: optional `harness?: #Line`, `model?: #Line`, `prompt?: #DigestSet`,
    `context?: #DigestSet`, and `delegation?: [...{ principal: #Line, grant?: #Line }]`.

### Identity registry (`schema/identity.cue`)

[`schema/identity.cue`](../schema/identity.cue) (`package identity`) validates an instance's
governed identity registry (`identity/*.cue`), which `valley-identity compile` renders into
`known-signers`, `authorized_keys`, `grants`, and the two
[approval signers files](#approval-signers-files) ([`identity/render.go`](../identity/render.go)).

```sh
cue vet -c schema/identity.cue examples/identity/registry/*.cue
```

| Definition / field                 | Type / default                                | Rules                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| :--------------------------------- | :-------------------------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `boundaries.<name>` (`#Boundary`)  | `[#Name]: #Boundary`                          | Enforcement boundaries run by the instance (`#Name`: `=~"^[a-zA-Z0-9][a-zA-Z0-9._-]*$"`). Every boundary has `kind: "git-push" \| "registry" \| "approve" \| "request" \| "restack" \| "edge-read"`. A boundary of kind `edge-read` requires `destination: #Name`, and boundaries of other kinds forbid it (`readScopes`). Every `boundary` referenced by a grant must exist in `boundaries`.                                                                                                                                                                                                                                                                                                                                                                                       |
| `principals.<name>` (`#Principal`) | `[#Name]: #Principal`                         | Named principals: `kind: "human" \| "machine" \| "service"`, `keys: [...#Key]` (at least one key is required when the principal holds a grant at a boundary whose `kind` is not `"edge-read"`), `grants: [#Name]: #Grant` (`{ boundary: #Name, projects?: #Scope }`), `external: #External \| *null` (`{ kind: "domain" \| "did", handle: =~"^[^\\s]+$" }`), and `expires?: =~"^[0-9]{4}-[0-9]{2}-[0-9]{2}$"`. `expires` is **required** whenever `kind != "human"` or `external != null`. Principal names cannot be `anyone`.                                                                                                                                                                                                                                                      |
| `#Scope`                           | `"all" \| close({[#ProjectName]: #Identity})` | The projects a read grant covers: `"all"` for every project, or a map from project name to the publication identity declared in that project's `policy/read` ([Read policy](#read-policy-schemareadcue)). `{}` covers no projects. Every grant at an `edge-read` boundary requires `projects`, and grants at other boundaries forbid it (`readScopes`).                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `anyone` (`#Anyone`)               | `{ grants: [#Name]: #Grant }`                 | Optional. The read grants for a reader who presents no credential. `anyone` has no keys, no external identity, and no expiry, can hold grants only at `edge-read` boundaries (`readScopes`), and cannot be `genesis`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `#Key`                             | `class: "ssh-ed25519"`                        | `bound: "hardware" \| "host"`, `public: =~"^ssh-ed25519 [A-Za-z0-9+/]+={0,2}( [^\\n]*)?$"`, and optional `signs?: =~"^[^\\s+]+$"` (when set, `identity compile` emits a verifier key in `known-signers`), and optional `attestation?: #Attestation`. A key with an `attestation` must be `bound: "hardware"`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `#Attestation`                     | `slot`, `f9`                                  | A YubiKey PIV attestation of the key: `slot`, the certificate the YubiKey wrote for the PIV slot holding the key, and `f9`, the YubiKey's own attestation certificate, which signed it. Each is one PEM certificate and nothing else (`#Certificate`). `identity compile` checks what they say; see [Approval signers files](#approval-signers-files).                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `genesis` and governance checks    | `genesis: #Name & !="anyone"`                 | `genesis` must be a key in `principals` that holds at least one grant at a boundary with `kind == "registry"` (`genesisGovernance: [_, ...]`), and no principal with `external != null` may hold a `registry` boundary grant (`externalGovernance`). At compile time, `identity compile` omits principals with `expires <= now` and fails if no unexpired principal holds a `registry` grant, if two principals holding `git-push` grants share a public key, if a `git-push` key conflicts with a host-declared `authorizedKeys` tag, if a key that approves is also listed under another principal, if an `attestation` does not verify, or if the export holds a key that does not spell a schema field exactly (such as `Grants` beside `grants`) or a key twice in one object. |

#### Approval signers files

An approval signers file lists the keys whose signed approvals count. `identity compile` writes two
of them, each only when its flag names a path:

```sh
identity compile --repo /srv/git/instance.git --known-signers known-signers \
  --authorized-keys authorized_keys --grants grants \
  --approval-signers approval-signers --approval-signers-hardware approval-signers-hardware
```

Each line is a verifier key in the `known-signers` format, named by the principal who approves with
that key. For the example key of `example-operator`:

```text
example-operator+3649fd12+AT/3+vgQhY5cdQ4AqspQ1A2yW60nn4j1FOyx04WfuQjc
```

- **`approval-signers`** lists every key of every unexpired `human` principal holding the approve
  grant, at a boundary of kind `approve` or `request`. Software keys are listed too.
- **`approval-signers-hardware`** lists the hardware approval keys: the keys from `approval-signers`
  whose entry carries an `attestation` that verifies and says the touch policy is `always`. The
  YubiKey then asks for a touch before every signature.
- `approval verify` opens approval notes under either file
  ([Approval statement](#approval-statement-the-valleyapprovalv1)). With `identity.enable` on, the
  host module has `valley-identity` write both into its state directory, `valley-signers` publish
  both at `refs/the-valley/signers`, and each controller take their paths (`implemented`). No gate
  reads them (`not built`).
- [`examples/identity/attested/`](../examples/identity/attested/registry.cue) is an example registry
  enrolling a YubiKey key for `example-operator`. Its keys are examples, and its attestation chains
  to a test-only root, "the-valley example attestation root, not Yubico". The compiler refuses it,
  so an entry copied from it compiles only with the enrolling YubiKey's own certificates.

An `attestation` verifies when all of these hold:

1. The `slot` certificate chains through the entry's `f9` certificate and Yubico's PIV intermediates
   to Yubico Attestation Root 1, on the day the compilation is for (`--now`, default today).
2. The `f9` certificate is the one that signed the `slot` certificate.
3. The key in the `slot` certificate is the entry's `public` key.
4. The `slot` certificate states a PIN and touch policy, in two bytes of Yubico's extension
   `1.3.6.1.4.1.41482.3.8`. The first byte is the PIN policy: 1 never, 2 once per session, 3 always.
   The second byte is the touch policy: 1 never, 2 always, 3 cached. These are the values Yubico
   specifies. An extension of any other length, or a byte with any other value, fails the
   compilation.

The compiler carries that root and those intermediates, in
[`identity/yubico/`](../identity/yubico/attestation-root-1.pem), and a registry cannot add others.
The root is Yubico's `yubico-ca-1.pem`, with the SHA-256 fingerprint Yubico publishes:

```text
62:76:0C:6A:6E:F9:16:79:F4:54:C8:90:2B:80:FD:00:98:25:B3:F2:5D:A9:0F:1F:BA:CE:2E:C6:58:6C:D5:A8
```

The compiler reports each attestation that verifies on stderr, with the YubiKey's serial number,
firmware, PIN policy and touch policy. Whoever reviews an enrollment checks them there. For a
YubiKey with serial number 12345678, enrolled as the first key of `example-operator`:

```text
identity: example-operator: key 0 is on YubiKey serial 12345678, firmware 5.7.4, PIN policy always, touch policy always; it approves as a hardware key
```

Who can do what, and what stops them:

- **Whoever can land a registry change can enroll a key and its attestation.** The registry's own
  governance decides who that is.
- **Only Yubico's chain makes a key a hardware approval key.** A registry entry cannot add a root or
  an intermediate. It needs an attestation that Yubico's chain signs, for that exact key, with touch
  policy `always`. `bound: "hardware"` without an attestation does not make a hardware approval key.
- **Evidence that does not verify stops the compilation.** An attestation naming another key,
  altered, missing its `f9` certificate, chaining to another root, or stating a policy Yubico does
  not specify fails the whole compilation, and the last good files stay as they were. The key is
  never compiled as a software key instead.
- **A cached or never touch policy is not hardware.** Such a key is in `approval-signers` and not in
  `approval-signers-hardware`. With a cached policy, one touch allows further signatures for 15
  seconds.
- **One approval key belongs to one principal.** A key that approves and is also listed under
  another unexpired principal fails the compilation. A line in either file therefore names the only
  principal holding its key.
- **Enrolling someone else's attested key gains nothing.** An approval still needs a signature from
  the device that holds the key.

Limits:

- The compiler trusts Yubico's root, and the YubiKey's firmware, to state the touch policy
  truthfully.
- An attestation chaining to Yubico's older PIV root, used before firmware 5.7.4, does not verify.
- The PIN policy is reported, and nothing requires one.
- The files hold keys, not serial numbers. The compile report and the attestation link a key to its
  device.

##### Authority stamp

Each approval signers file `identity compile` writes opens with one line naming what the file
renders:

```text
# valley-approval-authority-v1 ref=refs/heads/main commit=<object ID> day=<YYYY-MM-DD>
```

- **`ref`** is `--ref`. **`commit`** is the full lowercase object ID of the commit that ref resolved
  to, which every registry document was read from, even when the ref moves during the compilation.
  **`day`** is the UTC day expiry was judged on: `--now`, or today.
- The fields come in this order, one space apart, and the line closes with a newline. A file with no
  commit to name would say `ref=none commit=none`; `identity compile` always reads a commit.
- Readers of verifier keys treat the line as a comment. `approval.ReadAuthority`
  ([`approval/authority.go`](../approval/authority.go)) reads only the first line, up to 512 bytes,
  leaving the rest of the stream unread. It refuses a missing, unsupported-version, malformed,
  unclosed, or longer first line. A later line opening like a stamp is a comment, as it is to every
  reader.
- A file is fresh while `ref` still holds `commit` in the instance repository and today, in UTC, is
  `day` (`Authority.Fresh`, `implemented`). A file from another day is stale whatever its commit,
  and one with no commit provenance is never fresh. Nothing calls it (`not built`).
- `valley-signers` publishes the files without the stamp line, so a compilation that changes only
  the stamp leaves the publication as it was.

### Node frontmatter and bus events (`schema/node.cue`, `schema/events.cue`)

Two additional CUE schemas validate knot frontmatter and NATS bus payloads:

```sh
cue vet -c -d '#Node' schema/node.cue frontmatter.yaml
cue vet -d '#RefUpdated' schema/events.cue payload.json
```

- **[`schema/node.cue`](../schema/node.cue) (`package knowledge`):** Defines `#Node`, `#Graph`, and
  `#Directories`. The `knot-agree` flake check verifies that `#Node` and `knot/` enforce the same
  frontmatter rules (note that `#GraduationTarget` in `schema/node.cue` also admits `*.md` paths for
  tree-based test graphs, whereas the live plan graph in [`knot/graph.go`](../knot/graph.go)
  requires `graduated_into` to name a local `oc-*` or `qn-*` knot; historical nodes under
  `archive/.the-valley/` are frozen read-only history and are not checked against today's schema).
- **[`schema/events.cue`](../schema/events.cue) (`package valley`):** Defines the three NATS event
  payloads published under `valley.git.<repo>.<event>` when the optional host event bus is enabled
  (`services.valley.bus.enable`, a `deployment choice`; publication is best-effort and never blocks
  a push or landing):
  - `#RefUpdated`: `{ event: "ref-updated", repo, ref, old, new }` (published by the host's
    post-receive publisher hook, by the integrator on landing, and by `valley replay`).
  - `#IntegrationSucceeded`:
    `{ event: "integration-succeeded", repo, change, target, old, new, transferred: [...#CheckName] }`
    (published by the integrator when a request lands).
  - `#RequestStale`:
    `{ event: "request-stale", repo, change, target, tip, reason: "conflict" | "evidence", checks: [...#CheckName] }`
    (published by the integrator when a request cannot land because of a merge conflict or
    non-transferring check evidence).
