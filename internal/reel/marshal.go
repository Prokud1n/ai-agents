package reel

import (
	"encoding/json"
	"fmt"
)

// The lists of the files the commands write are [] when empty, never null: the agents and the next commands read them
// as lists. Save them by pointer (Save(path, &timeline)): the methods have pointer receivers.

// MarshalJSON writes the empty lists of the timeline as [].
func (t *Timeline) MarshalJSON() ([]byte, error) {
	type plain Timeline

	out := plain(*t)
	out.Parts, out.Joints, out.Words = nonNil(out.Parts), nonNil(out.Joints), nonNil(out.Words)
	out.Subtitles, out.Titles = nonNil(out.Subtitles), nonNil(out.Titles)

	return marshal("timeline", &out)
}

// MarshalJSON writes the empty lists of the measurements as [].
func (m *Measure) MarshalJSON() ([]byte, error) {
	type plain Measure

	out := plain(*m)
	out.Pauses, out.Joints = nonNil(out.Pauses), nonNil(out.Joints)
	out.Subtitles, out.Titles = nonNil(out.Subtitles), nonNil(out.Titles)
	out.SuspectWords = nonNil(out.SuspectWords)

	return marshal("measure", &out)
}

// MarshalJSON writes the empty list of the differences as [].
func (r *Retranscribe) MarshalJSON() ([]byte, error) {
	type plain Retranscribe

	out := plain(*r)
	out.Diffs = nonNil(out.Diffs)

	return marshal("retranscribe", &out)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}

	return s
}

func marshal(name string, v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("failed to encode %s: %w", name, err)
	}

	return data, nil
}
