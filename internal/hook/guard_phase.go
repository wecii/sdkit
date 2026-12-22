package hook

import "github.com/wecii/sdkit/internal/sdd"

func init() {
	Register(PreToolUse, []string{"Edit", "Write"}, "guard-phase", guardPhase)
}

// guardPhase lets code change only in the phase that allows it (the rule is sdd.Env.Gate).
// A hook may refuse, but the last word is the user's: a refusal is always an ask (the host's permission prompt), never a
// hard deny. SDD_MODE=off disables the guard.
func guardPhase(in *Input) Decision {
	if in.Path == "" {
		return Decision{}
	}
	e := sdd.New(in.Root)
	mode := e.Mode()
	if mode == "off" || !e.P.Found { // not a kit project: nothing to enforce (the bash denied here too)
		return Decision{}
	}
	ok, why := e.Gate("edit", in.Path)
	return refusal(ok, why, mode)
}

func refusal(ok bool, why, mode string) Decision {
	if ok {
		return Decision{}
	}
	return Decision{Kind: Ask, Reason: why}
}
