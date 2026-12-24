package installer

import "testing"

// Every evolution CLI verb must survive the product rename: a scaffolded
// product's docs and gates keep naming `gogogo <verb>` because that is the
// evolution binary. A missing verb here turns `gogogo profile` into
// `<product> profile` in the generated docs and the scaffold proof fails in
// the product's own check-docs.
func TestEvolutionCommandREProtectsEveryVerb(t *testing.T) {
	for _, verb := range []string{
		"recipe install", "locales --set en-US", "doctor --json",
		"generate --check", "shape check", "new feature reports",
		"export whiteboard", "migrate --files", "advise --need x",
		"profile --dir ./my-app", "verify --dir ./my-app",
	} {
		if !evolutionCommandRE.MatchString("gogogo " + verb) {
			t.Errorf("`gogogo %s` is not protected by evolutionCommandRE", verb)
		}
	}
}
