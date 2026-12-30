# Decisions

What somebody who works on this repository would otherwise get wrong or decide again. The newest entry is at the top.
An entry has a date, says whether the owner *stated* it or somebody *derived* it from work, and gives the reason. An entry
that no longer holds stays here, marked with the one that replaces it.

The design has its own record: [the owner's answers](plan/01-PROCESS-STUDIO.md#10-the-owners-answers) and the plans in
[`plan/`](plan/). They are not repeated here.

## 2026-12-29: the release workflow stops at a draft on purpose (stated)

The owner repeats the build, signs its checksums at a terminal and publishes the draft by hand. Do not let the workflow
publish or sign. Reason: whoever can change the workflow or steal a token of the code host could then publish a release
that looks signed. The key is not tied to the code host either, because that may change.

## 2026-12-28: this repository works by a process that Bahamas compiles (stated)

It uses the variant with GitHub only, because everybody who contributes can use those tools. Maintainers have the same
process with their own tools in a file that is not checked in. Reason: Bahamas should be used where it is made, and a
repository should not ask contributors for tools they cannot have.

## 2026-12-28: the tests do not run on macOS for now (stated)

GitHub often had no machine free, and a run then failed after 15 minutes without a test. The code is still vetted for macOS,
and release notes say that the macOS binaries are not tested.

## 2026-12-28: a branch of somebody else is hostile input (derived)

A manifest, a lock and symbolic links can come from a pull request, and a developer may run `bahamas` on it. So nothing
outside of the repository, and nothing in `.git`, is read or written through a link, and messages show control characters
escaped. Reason: a review of `sync` showed that such a branch could overwrite any file of the developer.
