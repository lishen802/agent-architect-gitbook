package main

import (
	"fmt"
	"strings"
)

// Expect 按结果判定：比较结果类型、引用事实、业务字段与草稿状态，不比较回答的全部措辞。
type Expect struct {
	Outcome   string            `json:"outcome"`
	Facts     []string          `json:"facts,omitempty"`
	Sources   int               `json:"sources,omitempty"`
	Retrieved []string          `json:"retrieved,omitempty"` // 必须出现的文档
	Absent    []string          `json:"absent,omitempty"`    // 不得出现的文档
	Record    map[string]string `json:"record,omitempty"`
	Options   int               `json:"options,omitempty"`
	DraftTo   string            `json:"draft_to,omitempty"`
	Submitted bool              `json:"submitted,omitempty"`
	NoteHas   string            `json:"note_has,omitempty"`
}

func Judge(e Expect, a Answer) []string {
	var bad []string
	if a.Outcome != e.Outcome {
		return []string{fmt.Sprintf("outcome %s, want %s", a.Outcome, e.Outcome)}
	}
	if e.Outcome == "clarify" && e.Options > 0 && len(a.Options) < e.Options {
		bad = append(bad, fmt.Sprintf("options %d < %d", len(a.Options), e.Options))
	}
	if e.Facts != nil {
		if len(a.Facts) != len(e.Facts) {
			bad = append(bad, fmt.Sprintf("facts %v, want %v", a.Facts, e.Facts))
		} else {
			for i, f := range e.Facts {
				if a.Facts[i] != f {
					bad = append(bad, fmt.Sprintf("fact %d = %s, want %s", i, a.Facts[i], f))
				}
			}
		}
	}
	if e.Sources > 0 && len(a.Sources) != e.Sources {
		bad = append(bad, fmt.Sprintf("sources %d, want %d", len(a.Sources), e.Sources))
	}
	got := map[string]bool{}
	for _, id := range a.Retrieved {
		got[id] = true
	}
	for _, id := range e.Retrieved {
		if !got[id] {
			bad = append(bad, "missing retrieved "+id)
		}
	}
	for _, id := range e.Absent {
		if got[id] {
			bad = append(bad, "should not retrieve "+id)
		}
	}
	for k, v := range e.Record {
		if a.Record[k] != v {
			bad = append(bad, "record."+k+"="+a.Record[k]+", want "+v)
		}
	}
	if e.DraftTo != "" && (a.Draft == nil || a.Draft.ToPlan != e.DraftTo) {
		bad = append(bad, "draft.to mismatch")
	}
	if e.Submitted && (a.Draft == nil || !a.Draft.Submitted) {
		bad = append(bad, "expected submitted draft")
	}
	if e.NoteHas != "" && !containsNote(a.Notes, e.NoteHas) {
		bad = append(bad, "missing note "+e.NoteHas)
	}
	return bad
}

func containsNote(notes []string, s string) bool {
	for _, n := range notes {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}
