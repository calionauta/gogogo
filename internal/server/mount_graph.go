package server

import (
	"github.com/calionauta/gogogo/config"
	graphfeat "github.com/calionauta/gogogo/features/graph"
	graphhandlers "github.com/calionauta/gogogo/features/graph/handlers"
	"github.com/calionauta/gogogo/internal/auth"
)

func mountGraph(m *Router, a *auth.Auth, cfg *config.Config) {
	h := graphhandlers.NewHandler(a, cfg)
	wireGraphDagnats(h, cfg)
	attachGraphPresence(h)
	m.MountFeature(h.Recipe())
	MountSubtree(m, graphfeat.AssetPath, graphfeat.StaticHandler())
}
