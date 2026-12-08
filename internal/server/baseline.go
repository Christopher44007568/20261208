package server

import (
	"context"

	"cspreplay/internal/replay"
	"cspreplay/internal/store"
)

// EnsureBaseline creates the immutable full replay under the seed policy
// when the store has no runs yet. It is called at process startup and by
// tests so the workbench always opens with visible replay results.
func (srv *Server) EnsureBaseline(ctx context.Context) error {
	if len(srv.Store.Runs()) > 0 {
		return nil
	}
	run, err := srv.Engine.Execute(ctx, replay.Request{
		Trigger:             "seed",
		Scope:               store.Scope{Kind: "all"},
		TestEndpointVersion: TestEndpointVersion,
	}, store.NewID("run"))
	if err != nil {
		return err
	}
	return srv.Store.AppendRun(run)
}
