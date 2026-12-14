package server

import (
	"context"

	graphhandlers "github.com/calionauta/gogogo/features/graph/handlers"
	appgoakt "github.com/calionauta/gogogo/internal/goakt"
	graphservice "github.com/calionauta/gogogo/internal/graph"
)

// attachGraphPresence connects the GoAkt room roster to the panorama graph
// when the actor host is running. Kept in its own file so trimming goakt
// deletes the file cleanly without leaving a dangling import in mount_graph.go.
func attachGraphPresence(h *graphhandlers.Handler) {
	if roomHost := appgoakt.Default(); roomHost != nil {
		h.SetPresenceReader(presenceReader{host: roomHost})
	}
}

// presenceReader adapts the GoAkt room host to the graph seam, converting
// roster members into graph members. The interface lives in the graph
// domain; the engine import stays here.
type presenceReader struct{ host *appgoakt.Host }

func (p presenceReader) Roster(ctx context.Context, room string) (graphservice.Roster, error) {
	ro, err := p.host.Roster(ctx, room)
	if err != nil {
		return graphservice.Roster{}, err
	}
	members := make([]graphservice.Member, 0, len(ro.Members))
	for _, m := range ro.Members {
		members = append(members, graphservice.Member{Name: m.Name, LastSeen: m.LastSeen})
	}
	return graphservice.Roster{Members: members, Presenter: ro.Presenter, Generation: ro.Generation}, nil
}
