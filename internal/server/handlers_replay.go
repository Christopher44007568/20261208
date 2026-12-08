package server

import (
	"context"
	"net/http"

	"cspreplay/internal/replay"
	"cspreplay/internal/store"
)

func stampEndpoint(req *replay.Request) {
	if req.TestEndpointVersion == "" {
		req.TestEndpointVersion = TestEndpointVersion
	}
}

func (srv *Server) handleReplaySync(w http.ResponseWriter, r *http.Request) {
	var req replay.Request
	if !decodeBody(w, r, &req) {
		return
	}
	stampEndpoint(&req)
	runID := store.NewID("run")
	run, err := srv.Engine.Execute(r.Context(), req, runID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := srv.Store.AppendRun(run); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (srv *Server) handleReplayStart(w http.ResponseWriter, r *http.Request) {
	var req replay.Request
	if !decodeBody(w, r, &req) {
		return
	}
	stampEndpoint(&req)
	job := srv.Jobs.Start(req)
	writeJSON(w, http.StatusAccepted, map[string]any{"runId": job.ID, "status": "running"})
}

func (srv *Server) handleReplayJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if job, ok := srv.Jobs.Get(id); ok {
		if !job.Done() {
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "running"})
			return
		}
		if job.err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"id": id, "status": "failed", "error": job.err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, job.Run())
		return
	}
	run, ok := srv.Store.Run(id)
	if !ok {
		writeError(w, http.StatusNotFound, "回放任务不存在: "+id)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (srv *Server) handleReplayCancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if srv.Jobs.Cancel(id) {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "cancelRequested": true})
		return
	}
	if run, ok := srv.Store.Run(id); ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "cancelRequested": false, "status": run.Status,
			"message": "回放已结束，无需取消",
		})
		return
	}
	writeError(w, http.StatusNotFound, "回放任务不存在: "+id)
}

func (srv *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"runs": srv.Store.Runs()})
}

func (srv *Server) handleRunDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, ok := srv.Store.Run(id)
	if !ok {
		writeError(w, http.StatusNotFound, "回放记录不存在: "+id)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (srv *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if _, err := srv.Store.Reset(srv.SeedReports, srv.SeedPolicy); err != nil {
		writeError(w, http.StatusInternalServerError, "重置失败: "+err.Error())
		return
	}
	// Recreate the baseline full replay under the seed policy so the UI is
	// populated immediately after a reset.
	req := replay.Request{
		Trigger:             "seed",
		Scope:               store.Scope{Kind: "all"},
		TestEndpointVersion: TestEndpointVersion,
	}
	run, err := srv.Engine.Execute(context.Background(), req, store.NewID("run"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "基线回放失败: "+err.Error())
		return
	}
	if err := srv.Store.AppendRun(run); err != nil {
		writeError(w, http.StatusInternalServerError, "基线回放记录失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"reset":         true,
		"baselineRunId": run.ID,
		"state":         srv.stateDTO(),
	})
}
