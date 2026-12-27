## Releases
<!-- bahamas:section id=releases -->

Every {{param.release.weekday}}, {{roles.owner}} publishes a release, unless a change ({{ref.changes}}) is
still in review.

```
# The changelog is made from a template. \{{version}} is filled in by the release script.
tickets of this release: {{tracker.name}}
```

## Translations
<!-- bahamas:section id=translations tags="translations" optional-if-unbound needs="tracker.comment" -->

Translators work in the tickets, so tell them there when a text changes.

## Changing this page

Anyone can propose a change, and {{roles.owner}} decides. A "no" gets a reason: {{knowledge.record_convention authority=stated text="the \"no\" and its reason"}}.
