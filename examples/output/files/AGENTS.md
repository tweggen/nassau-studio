<!-- bahamas:process-begin process lighthouse 1.2.0, binding files. Do not edit up to process-end; change the source and run bahamas sync. -->

# How the Lighthouse team works

This page is for people and coding agents alike. Questions about it go to the maintainer on duty.

## 1. Tickets

Work is tracked in the ticket files in `tickets/`. A ticket in `tickets/ideas/` waits for a human to shape it.

1. Find something to do: take the lowest number in `tickets/` that has `state: open`.
2. Claim it, so that nobody starts the same work: write your name and the branch fix/<ticket> into `tickets/<ticket>.md` and push that commit first.
3. Make a separate checkout: `git fetch origin && git worktree add --no-track -b fix/<ticket> ../<repo>-<ticket> origin/main`.
4. If you find another defect on the way:
   1. file it: create `tickets/<number>.md` with the title "what goes wrong, and where";
   2. go on with your own ticket.
5. If you cannot finish, say how far you got: add a dated line at the end of `tickets/<ticket>.md`.

An idea that nobody has thought through is filed for a human: create `tickets/ideas/<number>.md` with the title "the idea".
The number of a new ticket is the highest one in `tickets/` plus one.

## 2. Changes

- Every change starts from a ticket (§1) and gets a pull request: `gh pr create --repo example/lighthouse --head <branch> --title "<title>" --body "<text>"`.
- The change is written by the author and reviewed by someone who did not write the change. Without a review
  after 3 days, the maintainer on duty decides.
- Push with `[ "$(gh pr view <pr> --repo example/lighthouse --json state --jq .state)" = OPEN ] && git push`.
- Set the ticket to review: set `state: review` in `tickets/<ticket>.md`. After the merge, close it:
  set `state: done` in `tickets/<ticket>.md`. Nothing checks this, so first confirm the merge with `gh pr view <pr> --repo example/lighthouse --json state,mergedAt,mergeCommit`.

| Kind of change | Who agrees |
|---|---|
| Documentation | someone who did not write the change |
| Public API | someone who did not write the change and the maintainer on duty |

A change to the website needs a screenshot in the pull request.

## 3. What we know

- Before you change something odd, find out why it is odd: read `NOTEBOOK.md`.
- When the maintainer on duty states a rule, record it: add a dated entry to `NOTEBOOK.md`, marked `stated`, with the reason.
- When a rule no longer holds, withdraw it: mark the old entry in `NOTEBOOK.md` as replaced and name the new one.
  A new entry changes nothing about an old one, so mark the old one yourself.
- Read what is known about the part you work on: look for a `README.md` beside the code.

## 4. Releases

Every Thursday, the maintainer on duty publishes a release, unless a change (§2) is
still in review.

1. Check that `main` is green: run the tests by hand.
2. Decide the version number.
3. Read `CHANGELOG.md` as a user would.
4. Read the documentation of everything that is new.
5. Build the package.
6. Install it in an empty project.
7. Try the examples there.
8. Tag the commit.
9. Upload the package.
10. Tell the users:
    - what is new, from the changelog;
    - what they have to change.

The website in all languages follows on the same day.

```
# The changelog is made from a template. {{version}} is filled in by the release script.
tickets of this release: the ticket files in `tickets/`
```

## 5. Translations

Translators work in the tickets, so tell them there when a text changes.

## Changing this page

Anyone can propose a change, and the maintainer on duty decides. A "no" gets a reason: add a dated entry to `NOTEBOOK.md`, marked `stated`, with the reason.

<!-- bahamas:process-end -->
