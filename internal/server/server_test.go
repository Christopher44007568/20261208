package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"smeditor/internal/fsm"
)

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewServer(New().Handler())
	t.Cleanup(srv.Close)

	body, _ := json.Marshal(demoProject())
	resp, err := http.Post(srv.URL+"/api/sessions", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var created struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	return srv, created.SessionID
}

func demoProject() fsm.Project {
	return fsm.Project{
		SchemaVersion: fsm.CurrentSchemaVersion,
		ID:            "demo",
		Name:          "Demo",
		InitialState:  "idle",
		States: []fsm.State{
			{ID: "idle", Label: "Idle", X: 40, Y: 40},
			{ID: "work", Label: "Work", X: 240, Y: 40},
		},
		Transitions: []fsm.Transition{
			{ID: "t1", Source: "idle", Target: "work", Event: "start", Priority: 1},
		},
		Variables: []fsm.VariableDef{{ID: "n", Type: "number", Value: float64(0)}},
		Actions:   []fsm.ActionDef{},
		Scenarios: []fsm.Scenario{},
	}
}

func TestSimulateEndpointFullPath(t *testing.T) {
	srv, id := newTestServer(t)
	sc := fsm.Scenario{
		Variables: map[string]interface{}{"n": float64(0)},
		Events:    []string{"start"},
	}
	body, _ := json.Marshal(sc)
	resp, err := http.Post(srv.URL+"/api/sessions/"+id+"/simulate", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var trace fsm.Trace
	if err := json.NewDecoder(resp.Body).Decode(&trace); err != nil {
		t.Fatal(err)
	}
	if !trace.OK || trace.EndState != "work" || len(trace.Steps) != 2 {
		t.Fatalf("unexpected trace: %+v", trace)
	}
	if trace.Steps[0].StateID != "idle" || trace.Steps[1].TransitionID != "t1" {
		t.Fatalf("full hit path wrong: %+v", trace.Steps)
	}
}

func TestPublishBlockedAndRecovers(t *testing.T) {
	srv, id := newTestServer(t)

	// Break the project: duplicate priority.
	project := demoProject()
	project.Transitions = append(project.Transitions, fsm.Transition{
		ID: "t2", Source: "idle", Target: "work", Event: "start", Priority: 1,
	})
	body, _ := json.Marshal(project)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/sessions/"+id+"/project", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("project update failed: %v %v", resp, err)
	}

	resp, err := http.Post(srv.URL+"/api/sessions/"+id+"/publish", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on blocked publish, got %d", resp.StatusCode)
	}
	var blocked map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&blocked)
	resp.Body.Close()
	if blocked["blocked"] != true {
		t.Fatalf("publish should be blocked: %v", blocked)
	}

	// Fix and retry: publish succeeds.
	body, _ = json.Marshal(demoProject())
	req, _ = http.NewRequest(http.MethodPut, srv.URL+"/api/sessions/"+id+"/project", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if _, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Post(srv.URL+"/api/sessions/"+id+"/publish", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 after fix, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestSessionIsolation(t *testing.T) {
	srv, idA := newTestServer(t)
	bodyB, _ := json.Marshal(demoProject())
	resp, err := http.Post(srv.URL+"/api/sessions", "application/json", bytes.NewReader(bodyB))
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	idB := created.SessionID

	// Mutate only session A with an unreachable state.
	projectA := demoProject()
	projectA.States = append(projectA.States, fsm.State{ID: "ghost", Label: "Ghost"})
	body, _ := json.Marshal(projectA)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/sessions/"+idA+"/project", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if _, err := http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}

	respA, _ := http.Get(srv.URL + "/api/sessions/" + idA + "/analysis")
	respB, _ := http.Get(srv.URL + "/api/sessions/" + idB + "/analysis")
	defer respA.Body.Close()
	defer respB.Body.Close()
	var analysisA, analysisB fsm.Analysis
	_ = json.NewDecoder(respA.Body).Decode(&analysisA)
	_ = json.NewDecoder(respB.Body).Decode(&analysisB)

	if analysisA.Publishable {
		t.Fatal("session A should be blocked by the unreachable state")
	}
	if !analysisB.Publishable {
		t.Fatal("session B must stay isolated and publishable")
	}
}

func TestConcurrentRequestsSameSession(t *testing.T) {
	srv, id := newTestServer(t)
	var wg sync.WaitGroup
	errs := make(chan error, 200)
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			sc := fsm.Scenario{Events: []string{"start"}, Variables: map[string]interface{}{"n": float64(i)}}
			b, _ := json.Marshal(sc)
			resp, err := http.Post(srv.URL+"/api/sessions/"+id+"/simulate", "application/json", bytes.NewReader(b))
			if err != nil {
				errs <- err
				return
			}
			resp.Body.Close()
			if resp.StatusCode != 200 {
				errs <- fmt.Errorf("status %d", resp.StatusCode)
			}
		}(i)
		go func() {
			defer wg.Done()
			resp, err := http.Get(srv.URL + "/api/sessions/" + id + "/analysis")
			if err != nil {
				errs <- err
				return
			}
			resp.Body.Close()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent request failed: %v", err)
	}
}

func TestEmbeddedAssetsOnly(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, err := http.Get(srv.URL + "/index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("embedded index not served: %d", resp.StatusCode)
	}

	// No outbound/host paths are exposed: parent traversal must not escape FS.
	resp2, err := http.Get(srv.URL + "/../../etc/passwd")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK && strings.Contains(readBody(resp2), "root:") {
		t.Fatal("server must only expose embedded local assets")
	}
}

func readBody(resp *http.Response) string {
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return buf.String()
}

func TestImportAndMappingFlow(t *testing.T) {
	srv, id := newTestServer(t)
	legacy := map[string]interface{}{
		"schemaVersion": 1,
		"name":          "Legacy",
		"entry":         "a",
		"nodes":         []map[string]interface{}{{"id": "a", "title": "A"}, {"id": "b", "title": "B"}},
		"links": []map[string]interface{}{{
			"id": "l1", "from": "a", "to": "b", "on": "go",
			"effects": []string{"unknownEffect"},
		}},
	}
	body, _ := json.Marshal(legacy)
	resp, err := http.Post(srv.URL+"/api/sessions/"+id+"/import", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var imported struct {
		Import struct {
			UnmappedActions []fsm.Unmapped `json:"unmappedActions"`
		} `json:"import"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&imported)
	resp.Body.Close()
	if len(imported.Import.UnmappedActions) != 1 ||
		imported.Import.UnmappedActions[0].LegacyID != "unknownEffect" {
		t.Fatalf("unknown action must enter pending mapping area: %+v", imported)
	}

	// Publishing with pending mappings is blocked.
	blocked, _ := http.Post(srv.URL+"/api/sessions/"+id+"/publish", "application/json", strings.NewReader("{}"))
	if blocked.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected blocked publish, got %d", blocked.StatusCode)
	}
	blocked.Body.Close()

	// Resolve by dropping the unknown reference.
	mapBody, _ := json.Marshal(map[string]string{"legacyId": "unknownEffect", "target": ""})
	mapped, err := http.Post(srv.URL+"/api/sessions/"+id+"/map-action", "application/json", bytes.NewReader(mapBody))
	if err != nil {
		t.Fatal(err)
	}
	mapped.Body.Close()
	if mapped.StatusCode != http.StatusOK {
		t.Fatalf("mapping failed: %d", mapped.StatusCode)
	}

	ok, err := http.Post(srv.URL+"/api/sessions/"+id+"/publish", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer ok.Body.Close()
	if ok.StatusCode != http.StatusOK {
		t.Fatalf("publish should succeed after mapping, got %d", ok.StatusCode)
	}
}
