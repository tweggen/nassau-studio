## Releases
<!-- bahamas:section id=releases -->

Every {{param.release.weekday}}, {{roles.owner}} publishes a release, unless a change ({{ref.changes}}) is
still in review.

1. Check that `{{workspace.main_branch}}` is green: {{ci.runs else "run the tests by hand"}}.
1. Decide the version number.
1. Read `CHANGELOG.md` as a user would.
1. Read the documentation of everything that is new.
1. Build the package.
1. Install it in an empty project.
1. Try the examples there.
1. Tag the commit.
1. Upload the package.
1. Tell the users:
   - what is new, from the changelog;
   - what they have to change.

<!-- bahamas:if tags="website, translations" -->
The website in all languages follows on the same day.
<!-- bahamas:end -->

```
# The changelog is made from a template. \{{version}} is filled in by the release script.
tickets of this release: {{tracker.name}}
```

## Translations
<!-- bahamas:section id=translations tags="translations" optional-if-unbound needs="tracker.comment, tracker.read" -->

Translators work in the tickets, so tell them there when a text changes.

## Changing this page

Anyone can propose a change, and {{roles.owner}} decides. A "no" gets a reason: {{knowledge.record_convention authority=stated text="the \"no\" and its reason"}}.
