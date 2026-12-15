package installer

import (
	"encoding/json"
	"io"
)

func printPlanJSON(w io.Writer, p scaffoldPlan) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(p)
}

// envelope is the single machine-readable document for apply runs: the plan as
// previewed plus the proof. Each dropped slice keeps its receipt in
// `.recipes/<id>.yml`, marked removed, which `recipe status` and `recipe source`
// still read.
type envelope struct {
	Plan     scaffoldPlan `json:"plan"`
	BuildOk  bool         `json:"buildOk"`
	BuildErr string       `json:"buildError,omitempty"`
	Next     nextSteps    `json:"next"`
}

func printEnvelopeJSON(w io.Writer, e envelope) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(e)
}

// applyRecipeSelection resolves the selector against the tree on disk.
// `none` drops all demo slices (best-effort when something kept still imports
// one), `all` keeps every demo slice, and `<ids>` keeps ONLY the listed demo
// slices and drops the rest (again gating each removal on surviving imports).
