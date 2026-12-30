<!-- bahamas:add to=changes -->
- **A change to the handling of passwords** also needs the agreement of {{roles.owner}}.
<!-- bahamas:optional-if-unbound -->
- Merge it only when the tests have passed ({{ref.checks}}): {{ci.status}}.
<!-- bahamas:end -->
<!-- bahamas:end -->

## Security reports
<!-- bahamas:section id=security-reports -->

1. File what was reported, without the details: {{tracker.file shaping=triage title="a security report"}}.
1. Give the details to {{roles.owner}} in person.
1. Once there is a fix, publish a release at once, on any day ({{ref.releases}}).
