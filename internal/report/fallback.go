package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wecii/sdkit/internal/state"
)

// Fallback is what work/<slug>/state.json and acceptances.jsonl say about a task. The report uses it only where telemetry
// recorded nothing: the step-based flow (`sdkit state`) writes no events, and without TELEMETRY=1 nothing else does either.
type Fallback struct {
	Risk, Step, Verdict string
	Updated             string
	Done, Total         int
	Accepted            int
	TelemetryOn         bool
}

// readFallback reads the work state of slug; the zero Fallback (with the telemetry setting) when there is none.
func (e *Env) readFallback(slug string) Fallback {
	f := Fallback{TelemetryOn: e.Get("TELEMETRY") == "1"}
	if s, err := state.Read(e.P, slug); err == nil && s != nil {
		f.Risk, f.Step, f.Verdict, f.Updated = s.Risk, s.Step, s.Verdict, s.Updated
		f.Total = len(s.Tasks)
		for _, st := range s.Tasks {
			if st == "done" {
				f.Done++
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(e.work(), slug, "acceptances.jsonl")); err == nil {
		for _, l := range bytes.Split(b, []byte("\n")) {
			if len(bytes.TrimSpace(l)) > 0 {
				f.Accepted++
			}
		}
	}
	return f
}

// pickRisk is the risk of a task before telemetry events speak: the open phase-machine task first, then the work state.
func pickRisk(open *string, f Fallback) *string {
	if open != nil {
		return open
	}
	return strp(f.Risk)
}

// noRecordWhy names the missing setting or step behind an empty tests or verification line.
func noRecordWhy(what string, f Fallback) string {
	if !f.TelemetryOn {
		return what + ": none recorded because TELEMETRY is off (set TELEMETRY=1 in sdkit.env; " + what + " results are events)"
	}
	return what + ": none recorded although TELEMETRY is on (no `sdkit sdd` test or verify step ran for this task)"
}

// fallbackLines are the validation lines state.json and acceptances.jsonl can still give, in a fixed order.
func fallbackLines(f Fallback) (tests, verification []string) {
	if f.Total > 0 {
		tests = append(tests, fmt.Sprintf("tasks %d/%d done (state.json)", f.Done, f.Total))
	}
	if f.Verdict != "" {
		verification = append(verification, f.Verdict+" (state.json)")
	}
	if f.Accepted > 0 {
		verification = append(verification, fmt.Sprintf("%d acceptance(s) (acceptances.jsonl)", f.Accepted))
	}
	return
}
