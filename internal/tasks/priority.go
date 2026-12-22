package tasks

// Priority values of a task. They are set when the plan is drafted and written to the task (tasks.json, the Jira label);
// nothing else (waves, dispatch, gates) reads them.
const (
	PriorityHigh   = "high"   // done first: nothing precedes it and other tasks wait for it
	PriorityMedium = "medium" // can run alongside others: independent, or in the middle of a chain
	PriorityLow    = "low"    // done last: it waits for others and nothing waits for it (qa always)
)

var priorityRank = map[string]int{PriorityHigh: 0, PriorityMedium: 1, PriorityLow: 2}

// ValidPriority reports whether p is one of the three values.
func ValidPriority(p string) bool { _, ok := priorityRank[p]; return ok }

// prioritize puts the tasks of a draft into three groups (first, parallel, last) and returns the priority of each ref.
// A group task takes the most urgent priority of its subtasks. A subtask also waits for what its group waits for.
func prioritize(ts []OutTask) map[string]string {
	group := map[string]bool{}
	deps := map[string][]string{}
	for _, t := range ts {
		deps[t.Ref] = t.DependsOn
		if t.Of != "" {
			group[t.Of] = true
		}
	}
	waits := map[string]bool{}   // ref has something it waits for
	awaited := map[string]bool{} // something waits for ref
	for _, t := range ts {
		for _, d := range t.DependsOn {
			waits[t.Ref], awaited[d] = true, true
		}
		if t.Of != "" && len(deps[t.Of]) > 0 {
			waits[t.Ref] = true
		}
	}
	out := map[string]string{}
	for _, t := range ts {
		if group[t.Ref] {
			continue
		}
		switch {
		case t.Area == "qa":
			out[t.Ref] = PriorityLow
		case !waits[t.Ref] && awaited[t.Ref]:
			out[t.Ref] = PriorityHigh
		case waits[t.Ref] && !awaited[t.Ref]:
			out[t.Ref] = PriorityLow
		default:
			out[t.Ref] = PriorityMedium
		}
	}
	for _, t := range ts {
		if t.Of == "" || !group[t.Of] {
			continue
		}
		if cur, ok := out[t.Of]; !ok || priorityRank[out[t.Ref]] < priorityRank[cur] {
			out[t.Of] = out[t.Ref]
		}
	}
	return out
}
