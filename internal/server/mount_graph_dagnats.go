package server

import (
	"context"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/features/graph/handlers"
	appdagnats "github.com/calionauta/gogogo/internal/dagnats"
	graphservice "github.com/calionauta/gogogo/internal/graph"
)

// wireGraphDagnats attaches the DagNats-backed workflow defs and live-run
// fetcher to the graph handler. It lives in its own file, owned by the dagnats
// unit, so trimming the engine drops only this wiring and the graph page stays
// mounted (degrades to an empty workflow document).
func wireGraphDagnats(h *handlers.Handler, cfg *config.Config) {
	h.SetWorkflowDefs([]string{appdagnats.OnboardingWorkflowJSON, appdagnats.ReminderWorkflowJSON})
	if cfg.DagNats.Enabled && cfg.DagNats.HTTPAddr != "" {
		h.SetRunFetcher(runFetcher{c: clientFor(cfg)})
	}
}

// runFetcher adapts the DagNats HTTP client to the graph RunFetcher seam,
// converting wire steps into graph statuses.
type runFetcher struct{ c *appdagnats.Client }

func clientFor(cfg *config.Config) *appdagnats.Client {
	return appdagnats.NewClient(cfg.DagNats.HTTPAddr)
}

func (f runFetcher) ListRuns(ctx context.Context, workflow string, limit int) ([]graphservice.Run, error) {
	summaries, err := f.c.ListRuns(ctx, workflow, limit)
	if err != nil {
		return nil, err
	}
	out := make([]graphservice.Run, 0, len(summaries))
	for _, s := range summaries {
		steps := make(map[string]graphservice.StepStatus, len(s.Steps))
		for id, st := range s.Steps {
			steps[id] = graphservice.StepStatus{Status: st.Status, Error: st.Error}
		}
		out = append(out, graphservice.Run{
			ID: s.RunID, Workflow: s.WorkflowID, Status: s.Status,
			CreatedAt: s.CreatedAt, Steps: steps,
		})
	}
	return out, nil
}
