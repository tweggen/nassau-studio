# How the Lighthouse team works

This page is for people and coding agents alike. Questions about it go to {{roles.owner}}.

## Tickets
<!-- bahamas:section id=tickets -->

Work is tracked in {{tracker.name}}. {{tracker.note.shaping}} {{tracker.note.fallback}}

1. Find something to do: {{tracker.next}}.
1. Claim it, so that nobody starts the same work: {{tracker.claim branch="fix/<ticket>"}}.
   {{tracker.claim.note.holder}}
1. Make a separate checkout: {{workspace.create_worktree branch="fix/<ticket>"}}.
1. If you find another defect on the way:
   1. file it: {{tracker.file title="what goes wrong, and where"}};
   <!-- bahamas:optional-if-unbound -->
   1. connect the two: {{tracker.link relation=caused_by}};
   <!-- bahamas:end -->
   1. go on with your own ticket.
1. If you cannot finish, say how far you got: {{tracker.comment}}.
   <!-- bahamas:optional-if-unbound -->
   Then give the ticket back: {{tracker.release}}.
   <!-- bahamas:end -->

An idea that nobody has thought through is filed for a human: {{tracker.file shaping=triage title="the idea"}}.
{{tracker.note.x_numbering}}

## Changes
<!-- bahamas:section id=changes -->

- Every change starts from a ticket ({{ref.tickets}}) and gets a pull request: {{codehost.open_pr}}.
- The change is written by {{roles.implementer}} and reviewed by {{roles.reviewer}}. Without a review
  after {{param.review.max_days}} days, {{roles.owner}} decides.
- {{codehost.merge_state.note.before_push else "Do not push to a merged branch."}}
- Set the ticket to review: {{tracker.set_state state=review}}. After the merge, close it:
  {{tracker.set_state state=done}}. {{tracker.set_state.note.merge_guard}}

| Kind of change | Who agrees |
|---|---|
| Documentation | {{roles.reviewer}} |
| Public API | {{roles.reviewer}} and {{roles.owner}} |

<!-- bahamas:if tags="website" -->
A change to the website needs a screenshot in the pull request.
<!-- bahamas:optional-if-unbound needs="deployment.live_revision" -->
Compare the live site with the merge commit before you call it published.
<!-- bahamas:end -->
<!-- bahamas:end -->

## Checks
<!-- bahamas:section id=checks optional-if-unbound -->

{{ci.name}} runs the tests. See the result of a pull request: {{ci.status}}. If it is red, look first
whether `{{workspace.main_branch}}` is red too: {{ci.runs}}.

## What we know
<!-- bahamas:section id=knowledge -->

- Before you change something odd, find out why it is odd: {{knowledge.ask}}.
- When {{roles.owner}} states a rule, record it: {{knowledge.record_convention authority=stated}}.
- When a rule no longer holds, withdraw it: {{knowledge.retire_rule}}.
  {{knowledge.retire_rule.note.replacing}}
- Read what is known about the part you work on: {{knowledge.brief else "look for a `README.md` beside the code"}}.
  {{knowledge.brief.note.delivery else ""}}
