package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var webAssets embed.FS

const maxReplayRequest = 2 << 20

func main() {
	addr := strings.TrimSpace(os.Getenv("ADDR"))
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("TraceDeck listening on http://%s", addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", handleHealth)
	mux.HandleFunc("/api/stub/targets", handleTargets)
	mux.HandleFunc("/api/stub/replay", handleReplayValidation)
	mux.Handle("/", staticHandler())
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self' 'unsafe-eval'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"ok": false, "error": "method_not_allowed", "allowed": allowed,
	})
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "service": "trace-replay-stub", "externalResources": false,
	})
}

type targetSpec struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	SemanticKey string   `json:"semanticKey"`
	Kind        string   `json:"kind"`
	Versions    []int    `json:"versions"`
	Aliases     []string `json:"aliases"`
	Sensitive   bool     `json:"sensitive"`
}

var targetCatalog = []targetSpec{
	{ID: "customer-name", Label: "客户姓名", SemanticKey: "customer-name", Kind: "text", Versions: []int{1, 2}, Aliases: []string{"客户姓名", "name"}},
	{ID: "order-note", Label: "订单备注", SemanticKey: "order-note", Kind: "textarea", Versions: []int{1, 2}, Aliases: []string{"订单备注", "note"}},
	{ID: "gift-wrap", Label: "礼品包装", SemanticKey: "gift-wrap", Kind: "checkbox", Versions: []int{1, 2}, Aliases: []string{"礼品包装", "gift"}},
	{ID: "card-secret", Label: "支付口令", SemanticKey: "card-secret", Kind: "password", Versions: []int{1, 2}, Aliases: []string{"支付口令", "secret"}, Sensitive: true},
	{ID: "offer-button", Label: "查看优惠", SemanticKey: "offer-button", Kind: "button", Versions: []int{1, 2}, Aliases: []string{"查看优惠", "offer"}},
	{ID: "submit-order", Label: "提交订单", SemanticKey: "submit-order", Kind: "submit", Versions: []int{1, 2}, Aliases: []string{"提交订单", "submit"}},
}

func handleTargets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "targets": targetCatalog, "externalResources": false,
		"selectionChanged": false,
	})
}

type replayEvent struct {
	ID            string          `json:"id"`
	Type          string          `json:"type"`
	TargetID      string          `json:"targetId"`
	TargetVersion int             `json:"targetVersion"`
	Sensitive     bool            `json:"sensitive"`
	Value         json.RawMessage `json:"value"`
	Key           json.RawMessage `json:"key"`
	Text          json.RawMessage `json:"text"`
}

type replayRequest struct {
	TraceID     string            `json:"traceId"`
	Events      []replayEvent     `json:"events"`
	Checkpoints []json.RawMessage `json:"checkpoints"`
}

func handleReplayValidation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}

	body := http.MaxBytesReader(w, r.Body, maxReplayRequest)
	defer body.Close()
	decoder := json.NewDecoder(body)
	var request replayRequest
	if err := decoder.Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "invalid_trace", "externalResources": false, "selectionChanged": false,
		})
		return
	}
	if err := ensureEOF(decoder); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "trailing_data", "selectionChanged": false})
		return
	}

	findings := validateReplay(request)
	status := http.StatusOK
	if len(findings["rejected"].([]string)) > 0 {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, map[string]any{
		"ok":                   status == http.StatusOK,
		"traceId":              request.TraceID,
		"validatedEvents":      len(request.Events),
		"checkpoints":          len(request.Checkpoints),
		"findings":             findings,
		"externalResources":    false,
		"selectionChanged":     false,
		"sideEffectsPerformed": false,
	})
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

func validateReplay(request replayRequest) map[string]any {
	rejected := make([]string, 0)
	sensitiveOmitted := 0
	submitSuppressed := 0
	for index, event := range request.Events {
		if strings.TrimSpace(event.ID) == "" {
			rejected = append(rejected, eventLabel(index)+":missing_id")
		}
		if event.Sensitive || len(event.Value) > 0 || len(event.Key) > 0 || len(event.Text) > 0 {
			if event.Sensitive && (len(event.Value) > 0 || len(event.Key) > 0 || len(event.Text) > 0) {
				rejected = append(rejected, eventLabel(index)+":sensitive_payload")
			}
			if event.Sensitive {
				sensitiveOmitted++
			}
		}
		if event.Type == "click" && event.TargetID == "submit-order" {
			submitSuppressed++
		}
		if event.TargetID != "" && event.TargetVersion < 1 {
			rejected = append(rejected, eventLabel(index)+":invalid_target_version")
		}
	}
	available := make(map[string]bool, len(targetCatalog))
	for _, target := range targetCatalog {
		available[target.ID] = true
	}
	for index, event := range request.Events {
		if event.TargetID != "" && !available[event.TargetID] {
			rejected = append(rejected, eventLabel(index)+":unknown_target")
		}
	}
	return map[string]any{
		"rejected":            rejected,
		"sensitiveOmitted":    sensitiveOmitted,
		"submitSuppressed":    submitSuppressed,
		"rebindSupported":     true,
		"checkpointSupported": true,
	}
}

func eventLabel(index int) string {
	return "event_#" + strconv.Itoa(index+1)
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		panic(err)
	}
	return http.FileServer(http.FS(sub))
}
