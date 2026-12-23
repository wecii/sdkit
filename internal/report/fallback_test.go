package report

import "testing"

func TestFallbackDecisions(t *testing.T) {
	for _, c := range []struct {
		name       string
		open       *string
		f          Fallback
		risk       string
		why        string
		tests, ver int
	}{
		{"open task wins over work state", ptr("high"), Fallback{Risk: "low"}, "high", "tests: none recorded because TELEMETRY is off (set TELEMETRY=1 in sdkit.env; tests results are events)", 0, 0},
		{"work state risk when no open task", nil, Fallback{Risk: "medium", TelemetryOn: true}, "medium", "tests: none recorded although TELEMETRY is on (no `sdkit sdd` test or verify step ran for this task)", 0, 0},
		{"tasks and verdict from state.json", nil, Fallback{Total: 2, Done: 2, Verdict: "PASS"}, "", "", 1, 1},
		{"acceptances count as verification", nil, Fallback{Accepted: 3}, "", "", 0, 1},
	} {
		got := ""
		if r := pickRisk(c.open, c.f); r != nil {
			got = *r
		}
		tl, vl := fallbackLines(c.f)
		if got != c.risk || len(tl) != c.tests || len(vl) != c.ver {
			t.Errorf("%s: risk %q tests %v verification %v", c.name, got, tl, vl)
		}
		if c.why != "" && noRecordWhy("tests", c.f) != c.why {
			t.Errorf("%s: why %q", c.name, noRecordWhy("tests", c.f))
		}
	}
}
