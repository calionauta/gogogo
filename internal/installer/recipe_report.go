package installer

// The machine shape of a recipe command's answer. One file, because these types
// are a contract with an agent rather than with the code that fills them: every
// one of them is read without prose and none of them is allowed to lose a
// bucket. plan.Counts() returns one per recipe.OpKind precisely so that
// write+fastForward+keep+obsolete+gone+conflict always adds up to the plan.

// recipeInstallReport is the machine shape of one install (or a plan-only run).
type recipeInstallReport struct {
	ID          string   `json:"id"`
	Version     string   `json:"version,omitempty"`
	Applied     bool     `json:"applied"`
	Write       int      `json:"write"`
	FastForward int      `json:"fastForward"`
	Keep        int      `json:"keep"`
	Obsolete    int      `json:"obsolete"`
	Gone        int      `json:"gone"`
	Conflict    int      `json:"conflict"` // gone+conflict: Counts' buckets must sum to the plan
	Conflicts   []string `json:"conflicts,omitempty"`
	Written     []string `json:"written,omitempty"`
	Removed     []string `json:"removed,omitempty"`
	Skipped     []string `json:"skipped,omitempty"`
	Receipt     string   `json:"receipt,omitempty"`
	Register    string   `json:"register,omitempty"`
	PolicyRows  []string `json:"policyRows,omitempty"`
	// Codegen says what was regenerated: an empty field means the step did not
	// apply to this recipe, "skipped" that the tool is not installed.
	Codegen  *codegenReport `json:"codegen,omitempty"`
	Problems []string       `json:"declarationProblems,omitempty"`
}
