package source

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.nassau-records.de/bahamas/internal/syntax"
)

// Profile is a kind of repository, and the tags that apply to it.
type Profile struct {
	About string   `toml:"about"`
	Tags  []string `toml:"tags"`
}

func checkProfiles(profiles map[string]Profile, tags []string, bad func(key []string, format string, args ...any)) {
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		key := []string{"profiles", name}
		p := profiles[name]
		if !syntax.IsWord(name) {
			bad(key, "must be named with a lower-case word")
		}
		if p.About == "" {
			bad(append(key, "about"), "is missing")
		} else if err := syntax.CheckPlain(p.About); err != nil {
			bad(append(key, "about"), "%s", err)
		}
		for i, tag := range p.Tags {
			if !slices.Contains(tags, tag) {
				bad(append(key, "tags"), "contains %q, which is not in the tags of %s", tag, ManifestName)
			} else if slices.Contains(p.Tags[:i], tag) {
				bad(append(key, "tags"), "lists %s twice", tag)
			}
		}
	}
}

// ProfileTags returns the tags that apply with a profile: its own, and more. The profile is empty if none
// is chosen, which is an error if there are some: a rule behind a tag would otherwise disappear unnoticed.
func (p *Process) ProfileTags(profile string, more []string) ([]string, error) {
	chosen, ok := p.Profiles[profile]
	switch {
	case profile == "" && len(p.Profiles) == 0:
		return more, nil
	case len(p.Profiles) == 0:
		return nil, fmt.Errorf("the process %s has no profiles, but the profile %q is chosen", p.Name, profile)
	case !ok:
		what := "and none is chosen"
		if profile != "" {
			what = fmt.Sprintf("but not %q", profile)
		}
		var list strings.Builder
		for _, name := range slices.Sorted(maps.Keys(p.Profiles)) {
			fmt.Fprintf(&list, "\n  %s: %s", name, p.Profiles[name].About)
		}
		return nil, fmt.Errorf("the process %s has profiles, %s. Name one with profile in the manifest, or with --profile without a manifest:%s", p.Name, what, &list)
	}
	tags := slices.Clone(chosen.Tags)
	for _, tag := range more {
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags, nil
}
