package main

import "fmt"

// Check verifies the invariants on a snapshot. It recomputes the verdict
// from the ledger independently of Team.assessLocked.
func Check(s Snapshot) []string {
	var v []string
	bad := func(format string, a ...any) { v = append(v, fmt.Sprintf(format, a...)) }
	accepted := map[string]bool{}
	for _, k := range s.Accepted {
		accepted[k] = true
	}
	briefs := map[string]Brief{}
	reserved := 0
	p := s.Policy
	// I3: scope and budget.
	if len(s.Briefs) > p.MaxBriefs {
		bad("I3 %d briefs exceed limit %d", len(s.Briefs), p.MaxBriefs)
	}
	for _, b := range s.Briefs {
		briefs[b.ID] = b
		reserved += b.MaxCalls * b.Attempt
		for _, name := range b.Tools {
			if tool, ok := Catalog[name]; !ok || !tool.ReadOnly {
				bad("I3 brief %s holds non read-only tool %s", b.ID, name)
			}
		}
		if b.Calls > b.MaxCalls {
			bad("I3 brief %s used %d calls, limit %d", b.ID, b.Calls, b.MaxCalls)
		}
		if b.Attempt < 1 || b.Attempt > p.MaxAttempts {
			bad("I3 brief %s attempt %d outside 1..%d", b.ID, b.Attempt, p.MaxAttempts)
		}
		// I5: the current attempt is accepted exactly when the status says so.
		if accepted[key(b.ID, b.Attempt)] != b.Status.Accepted() {
			bad("I5 brief %s#%d status %s disagrees with accepted set", b.ID, b.Attempt, b.Status)
		}
	}
	if reserved != s.Reserved || s.Reserved > p.TeamCalls {
		bad("I3 reserved %d, briefs reserve %d, team limit %d", s.Reserved, reserved, p.TeamCalls)
	}
	for k := range accepted {
		found := false
		for _, b := range s.Briefs {
			for a := 1; a <= b.Attempt; a++ {
				if key(b.ID, a) == k {
					found = true
				}
			}
		}
		if !found {
			bad("I5 accepted report %s has no matching brief attempt", k)
		}
	}
	// I1: one entry per source, seen only by accepted reports.
	sources := map[string]bool{}
	ids := map[string]Evidence{}
	for i, e := range s.Evidence {
		if e.ID != fmt.Sprintf("E%d", i+1) {
			bad("I1 evidence %d has id %s", i+1, e.ID)
		}
		if sources[e.Source] {
			bad("I1 source %s appears twice", e.Source)
		}
		sources[e.Source] = true
		ids[e.ID] = e
		if len(e.SeenBy) == 0 {
			bad("I1 evidence %s seen by nobody", e.ID)
		}
		for _, k := range e.SeenBy {
			if !accepted[k] {
				bad("I1 evidence %s comes from unaccepted report %s", e.ID, k)
			}
		}
	}
	// I2: claims cite ledger entries and come from accepted reports.
	for i, c := range s.Claims {
		if !accepted[key(c.Brief, c.Attempt)] {
			bad("I2 claim %d from unaccepted report %s", i+1, key(c.Brief, c.Attempt))
		}
		if len(c.Evidence) == 0 {
			bad("I2 claim %d has no evidence", i+1)
		}
		for _, id := range c.Evidence {
			e, ok := ids[id]
			if !ok {
				bad("I2 claim %d cites missing %s", i+1, id)
			} else if !contains(e.SeenBy, key(c.Brief, c.Attempt)) {
				bad("I2 claim %d cites %s that its report did not observe", i+1, id)
			}
		}
	}
	// I4: a closed team has no open brief and a verdict that follows the rule.
	if a := s.Closed; a != nil {
		for _, b := range s.Briefs {
			if b.Status == Open {
				bad("I4 closed team has open brief %s", b.ID)
			}
		}
		sup, ref := map[string]bool{}, map[string]bool{}
		for _, c := range s.Claims {
			for _, id := range c.Evidence {
				if c.Stance == Supports {
					sup[ids[id].Source] = true
				} else {
					ref[ids[id].Source] = true
				}
			}
		}
		facts := map[string]bool{}
		for _, e := range s.Evidence {
			facts[e.Fact] = true
		}
		missing := 0
		for _, f := range RequiredFacts {
			if !facts[f] {
				missing++
			}
		}
		want := "insufficient"
		switch {
		case len(sup) > 0 && len(ref) > 0:
			want = "contested"
		case len(ref) > 0:
			want = "refuted"
		case missing > 0:
			want = "incomplete"
		case len(sup) >= p.MinSources:
			want = "supported"
		}
		if a.Verdict != want {
			bad("I4 verdict %s, rule gives %s", a.Verdict, want)
		}
		if len(a.SupportSources) != len(sup) || len(a.RefuteSources) != len(ref) || len(a.Missing) != missing {
			bad("I4 assessment counts disagree with ledger")
		}
	}
	return v
}
