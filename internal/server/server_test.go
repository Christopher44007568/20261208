package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"cfeditor/internal/model"
)

func newTestServer(t *testing.T) (http.Handler, *Server) {
	t.Helper()
	s := New(t.TempDir())
	return s.Routes(), s
}

func TestRecordsFollowCallOrder(t *testing.T) {
	handler, _ := newTestServer(t)
	paths := []string{"/api/graph", "/api/diagnostics", "/api/graph", "/api/records"}
	for _, p := range paths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/records", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var body struct {
		Records []model.Record `json:"records"`
		Order   string         `json:"order"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	// The records call appends its own entry only after the response is
	// written, so exactly the four preceding calls are returned.
	if len(body.Records) != 4 {
		t.Fatalf("expected 4 ordered records, got %d", len(body.Records))
	}
	for i := range body.Records {
		if body.Records[i].Seq != i+1 {
			t.Fatalf("record seq out of order at %d: %+v", i, body.Records[i])
		}
	}
	for i, p := range paths {
		if body.Records[i].Path != p {
			t.Fatalf("record %d path = %q, want %q", i, body.Records[i].Path, p)
		}
	}
}

func TestTransactionEndpointMetadataAndConflict(t *testing.T) {
	handler, _ := newTestServer(t)

	okBody, _ := json.Marshal(model.TxRequest{
		Ops: []model.Op{{
			Type: model.OpAddNode,
			Node: &model.Node{ID: "n1", Name: "N1", Width: 40, Height: 40},
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewReader(okBody))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid tx should return 200, got %d: %s", rec.Code, rec.Body.String())
	}

	badBody, _ := json.Marshal(model.TxRequest{
		Ops: []model.Op{{
			Type: model.OpAddEdge,
			Edge: &model.Edge{ID: "bad", From: "n1", To: "ghost", Kind: model.EdgeSequence},
		}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/transactions", bytes.NewReader(badBody))
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("structural failure should return 409, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/records", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var body struct {
		Records []model.Record `json:"records"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	var txRec *model.Record
	for i := range body.Records {
		if body.Records[i].Path == "/api/transactions" &&
			body.Records[i].Metadata["committed"] == "true" {
			txRec = &body.Records[i]
		}
	}
	if txRec == nil || txRec.Metadata["txId"] == "" || txRec.Metadata["committed"] != "true" {
		t.Fatalf("transaction record missing required metadata: %+v", txRec)
	}
}
