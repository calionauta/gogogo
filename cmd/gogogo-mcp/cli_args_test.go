package main

import (
	"slices"
	"testing"
)

func TestScaffoldCLIArgsVerify(t *testing.T) {
	base := scaffoldArgs{Name: "my-app", Owner: "acme", Dir: "/tmp/my-app", Shape: "web"}
	if got := scaffoldCLIArgs(base); slices.Contains(got, "--verify") {
		t.Errorf("default args must stay on the fast proof: %v", got)
	}
	if got := scaffoldCLIArgs(scaffoldArgs{Name: "my-app", Verify: true}); !slices.Contains(got, "--verify") {
		t.Errorf("verify:true dropped --verify: %v", got)
	}
}
