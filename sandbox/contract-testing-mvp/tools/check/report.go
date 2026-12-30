package check

import (
	"fmt"
	"strings"
)

func (r Result) Markdown() string {
	var b strings.Builder
	b.WriteString("# Contract check report\n\n")
	if r.OK() {
		b.WriteString("**Result: PASS.** Extracted edges, unresolved calls and findings match `expected/communication.json`.\n\n")
	} else {
		fmt.Fprintf(&b, "**Result: MISMATCH.** %d difference(s) from `expected/communication.json`. Review these first.\n\n", len(r.Mismatches))
		b.WriteString("## Mismatches\n\n")
		for _, m := range r.Mismatches {
			fmt.Fprintf(&b, "- MISMATCH: %s\n", m)
		}
		b.WriteString("\n")
	}
	b.WriteString("## Edges\n\n| Edge | Consumer → provider | Endpoint | Fields read | Call site |\n| --- | --- | --- | --- | --- |\n")
	for _, e := range r.Edges {
		fmt.Fprintf(&b, "| %s | %s → %s | `%s %s` | %s | `%s` |\n", e.ID, e.Consumer, e.Provider, e.Method, e.Path, strings.Join(e.Fields, ", "), e.Source)
	}
	b.WriteString("\n## Findings\n\n")
	if len(r.Findings) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString("| Edge | Field | Kind | Severity | Detail |\n| --- | --- | --- | --- | --- |\n")
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", f.Edge, f.Field, f.Kind, f.Severity, f.Detail)
		}
	}
	b.WriteString("\n## Unresolved calls\n\n")
	if len(r.Unresolved) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString("| Consumer | Method | Reason | Call site |\n| --- | --- | --- | --- |\n")
		for _, u := range r.Unresolved {
			fmt.Fprintf(&b, "| %s | %s | %s | `%s` |\n", u.Consumer, u.Method, u.Reason, u.Source)
		}
	}
	return b.String()
}
