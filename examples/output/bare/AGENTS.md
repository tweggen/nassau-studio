<!-- bahamas:process-begin process lighthouse 1.3.0, binding bare. Do not edit up to process-end; change the source and run bahamas sync. -->

# How the Lighthouse team works

This page is for people and coding agents alike. Questions about it go to the maintainer on duty.

## 1. Tickets

Work is tracked in GitHub Issues. An issue with the label `triage` waits for a human to shape it. Use `gh api` if `gh issue` fails.

1. Find something to do: `gh issue list --repo example/lighthouse --search "no:assignee -label:triage -label:blocked sort:created-asc"`.
2. Claim it, so that nobody starts the same work: `gh issue edit <ticket> --repo example/lighthouse --add-assignee @me`.
   The assignee holds an issue: `gh issue view <ticket> --repo example/lighthouse --json assignees`.
3. Make a separate checkout: `git fetch origin && git worktree add --no-track -b fix/<ticket> ../<repo>-<ticket> origin/main`.
4. If you find another defect on the way:
   1. file it: `gh issue create --repo example/lighthouse --title "what goes wrong, and where" --body "<text>"`;
   2. connect the two: `gh issue comment <ticket> --repo example/lighthouse --body "caused_by #<other>"`;
   3. go on with your own ticket.
5. If you cannot finish, say how far you got: `gh issue comment <ticket> --repo example/lighthouse --body "<text>"`.
   Then give the ticket back: `gh issue edit <ticket> --repo example/lighthouse --remove-assignee @me`.

An idea that nobody has thought through is filed for a human: `gh issue create --repo example/lighthouse --title "the idea" --body "<text>" --label triage`.

## 2. Changes

- Every change starts from a ticket (§1) and gets a pull request: `gh pr create --repo example/lighthouse --head <branch> --title "<title>" --body "<text>"`.
- The change is written by the author and reviewed by someone who did not write the change. Without a review
  after 3 days, the maintainer on duty decides.
- Push with `[ "$(gh pr view <pr> --repo example/lighthouse --json state --jq .state)" = OPEN ] && git push`.
- Set the ticket to review: `gh issue edit <ticket> --repo example/lighthouse --add-label review --remove-label <old state>`. After the merge, close it:
  `gh issue close <ticket> --repo example/lighthouse`. GitHub Issues does not check the pull request, so first confirm the merge with `gh pr view <pr> --repo example/lighthouse --json state,mergedAt,mergeCommit`.

| Kind of change | Who agrees |
|---|---|
| Documentation | someone who did not write the change |
| Public API | someone who did not write the change and the maintainer on duty |

A change to the website needs a screenshot in the pull request.

## 3. Checks

GitHub Actions runs the tests. See the result of a pull request: `gh pr checks <pr> --repo example/lighthouse`. If it is red, look first
whether `main` is red too: `gh run list --repo example/lighthouse --branch <branch>`.

## 4. What we know

- Before you change something odd, find out why it is odd: read `docs/DECISIONS.md`.
- When the maintainer on duty states a rule, record it: add a dated entry to `docs/DECISIONS.md`, marked `stated`, with the reason.
- When a rule no longer holds, withdraw it: mark the old entry in `docs/DECISIONS.md` as replaced and name the new one.
  A new entry changes nothing about an old one, so mark the old one yourself.
- Read what is known about the part you work on: look for a `README.md` beside the code.

## 5. Releases

Every Thursday, the maintainer on duty publishes a release, unless a change (§2) is
still in review.

1. Check that `main` is green: `gh run list --repo example/lighthouse --branch <branch>`.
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
tickets of this release: GitHub Issues
```

## 6. Translations

Translators work in the tickets, so tell them there when a text changes.

## Changing this page

Anyone can propose a change, and the maintainer on duty decides. A "no" gets a reason: add a dated entry to `docs/DECISIONS.md`, marked `stated`, with the reason.

<!-- bahamas:process-end -->
