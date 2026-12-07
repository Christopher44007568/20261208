package api

import (
	"net/http"

	"preview-isolator/internal/engine"
)

// buildExportDocument wraps sanitized body markup in a standalone HTML
// document. A strict CSP meta tag is embedded and no <script> can survive
// sanitization, so the export contains nothing executable.
func buildExportDocument(safeBody string) string {
	return "<!doctype html>\n" +
		"<html lang=\"en\">\n<head>\n" +
		"<meta charset=\"utf-8\">\n" +
		"<meta http-equiv=\"Content-Security-Policy\" " +
		`content="default-src 'none'; script-src 'none'; object-src 'none'">` + "\n" +
		"<title>Exported preview</title>\n" +
		"</head>\n<body>\n" +
		safeBody +
		"\n</body>\n</html>\n"
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	tpl, ok := s.store.GetTemplate(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "template not found")
		return
	}

	var p renderPayload
	if r.Body != nil {
		_ = decodeJSONBody(r, &p)
	}

	raw, err := engine.Render(tpl.Source, p.Data, engine.RenderOptions{LoopBudget: p.LoopBudget})
	if err != nil {
		if _, ok := err.(*engine.Error); ok {
			writeError(w, http.StatusUnprocessableEntity, "template_error", err.Error())
			return
		}
		if _, ok := err.(*engine.LoopBudgetError); !ok {
			writeError(w, http.StatusInternalServerError, "render_failed", err.Error())
			return
		}
		// Budget exhaustion still exports the safe partial output.
	}

	document := buildExportDocument(engine.Sanitize(raw))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="preview-export.html"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(document))
}
