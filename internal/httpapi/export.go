package httpapi

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
	"github.com/Christopher44007568/20261208/internal/store"
)

type exportSource struct {
	Version    string `json:"version"`
	Label      string `json:"label"`
	ReleasedAt string `json:"releasedAt"`
	Present    bool   `json:"present"`
	Value      any    `json:"value"`
}

type exportCell struct {
	EntityID    string       `json:"entityId"`
	EntityLabel string       `json:"entityLabel"`
	FieldKey    string       `json:"fieldKey"`
	FieldLabel  string       `json:"fieldLabel"`
	Status      string       `json:"status"`
	Left        exportSource `json:"left"`
	Right       exportSource `json:"right"`
	Note        string       `json:"note,omitempty"`
}

type exportDocument struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Sources     struct {
		Left  exportSource `json:"left"`
		Right exportSource `json:"right"`
	} `json:"sources"`
	Cells []exportCell `json:"cells"`
	Stats domain.Stats `json:"stats"`
}

type exportOptions struct {
	Statuses map[string]bool
	Columns  map[string]bool
	Entities map[string]bool
	Sides    map[string]bool
	Search   string
	Notes    bool
}

func parseExportOptions(r *http.Request) exportOptions {
	opts := exportOptions{
		Statuses: defaultStatusSet(),
		Columns:  map[string]bool{},
		Entities: map[string]bool{},
		Sides:    map[string]bool{"both": true, "only-left": true, "only-right": true},
		Search:   strings.TrimSpace(r.URL.Query().Get("search")),
		Notes:    r.URL.Query().Get("notes") != "0",
	}
	if raw := r.URL.Query().Get("statuses"); raw != "" {
		opts.Statuses = splitSet(raw)
	}
	if raw := r.URL.Query().Get("columns"); raw != "" {
		opts.Columns = splitSet(raw)
	}
	if raw := r.URL.Query().Get("entities"); raw != "" {
		opts.Entities = splitSet(raw)
	}
	if raw := r.URL.Query().Get("sides"); raw != "" {
		opts.Sides = splitSet(raw)
	}
	return opts
}

func defaultStatusSet() map[string]bool {
	return map[string]bool{
		domain.StatusChanged:   true,
		domain.StatusOnlyLeft:  true,
		domain.StatusOnlyRight: true,
	}
}

func splitSet(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out[part] = true
		}
	}
	return out
}

func rowSide(row domain.RowDiff) string {
	switch {
	case row.LeftPresent && row.RightPresent:
		return "both"
	case row.LeftPresent:
		return "only-left"
	default:
		return "only-right"
	}
}

func valueText(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case float64:
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10)
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return fmt.Sprint(value)
	}
}

func matchesSearch(row domain.RowDiff, search string) bool {
	if search == "" {
		return true
	}
	needle := strings.ToLower(search)
	if strings.Contains(strings.ToLower(row.EntityID), needle) ||
		strings.Contains(strings.ToLower(row.Label), needle) {
		return true
	}
	for _, cell := range row.Cells {
		if strings.Contains(strings.ToLower(valueText(cell.Left)), needle) ||
			strings.Contains(strings.ToLower(valueText(cell.Right)), needle) {
			return true
		}
	}
	return false
}

func buildExport(cmp *domain.Comparison, notes []store.Note, opts exportOptions) exportDocument {
	noteIndex := map[string][]string{}
	if opts.Notes {
		for _, note := range notes {
			key := note.EntityID + "\x1f" + note.ColumnKey
			noteIndex[key] = append(noteIndex[key], note.Text)
		}
	}
	doc := exportDocument{GeneratedAt: time.Now().UTC(), Stats: cmp.Stats}
	doc.Sources.Left = exportSource{Version: cmp.Left.ID, Label: cmp.Left.Label, ReleasedAt: cmp.Left.ReleasedAt, Present: true}
	doc.Sources.Right = exportSource{Version: cmp.Right.ID, Label: cmp.Right.Label, ReleasedAt: cmp.Right.ReleasedAt, Present: true}
	doc.Cells = make([]exportCell, 0)

	for _, row := range cmp.Rows {
		if len(opts.Entities) > 0 && !opts.Entities[row.EntityID] {
			continue
		}
		if !opts.Sides[rowSide(row)] || !matchesSearch(row, opts.Search) {
			continue
		}
		for _, cell := range row.Cells {
			if !opts.Statuses[cell.Status] {
				continue
			}
			if len(opts.Columns) > 0 && !opts.Columns[cell.ColumnKey] {
				continue
			}
			fieldLabel := cell.ColumnKey
			for _, col := range cmp.Columns {
				if col.Key == cell.ColumnKey {
					fieldLabel = col.Label
					break
				}
			}
			left := exportSource{
				Version: cmp.Left.ID, Label: cmp.Left.Label, ReleasedAt: cmp.Left.ReleasedAt,
				Present: cell.LeftPresent, Value: cell.Left,
			}
			right := exportSource{
				Version: cmp.Right.ID, Label: cmp.Right.Label, ReleasedAt: cmp.Right.ReleasedAt,
				Present: cell.RightPresent, Value: cell.Right,
			}
			item := exportCell{
				EntityID: row.EntityID, EntityLabel: row.Label, FieldKey: cell.ColumnKey,
				FieldLabel: fieldLabel, Status: cell.Status, Left: left, Right: right,
			}
			item.Note = strings.Join(noteIndex[row.EntityID+"\x1f"+cell.ColumnKey], " | ")
			if item.Note == "" && cell.ColumnKey != "__row" {
				item.Note = strings.Join(noteIndex[row.EntityID+"\x1f__row"], " | ")
			}
			doc.Cells = append(doc.Cells, item)
		}
	}
	return doc
}

func writeExportCSV(w http.ResponseWriter, filename string, doc exportDocument) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	writer := csv.NewWriter(&buf)
	header := []string{
		"entity_id", "entity_label", "field_key", "field_label", "status",
		"left_version_id", "left_version_label", "left_value",
		"right_version_id", "right_version_label", "right_value", "note",
	}
	if err := writer.Write(header); err != nil {
		httpError(w, http.StatusInternalServerError, "export_failed", err.Error())
		return
	}
	for _, cell := range doc.Cells {
		record := []string{
			cell.EntityID, cell.EntityLabel, cell.FieldKey, cell.FieldLabel, cell.Status,
			cell.Left.Version, cell.Left.Label, valueText(cell.Left.Value),
			cell.Right.Version, cell.Right.Label, valueText(cell.Right.Value), cell.Note,
		}
		if err := writer.Write(record); err != nil {
			httpError(w, http.StatusInternalServerError, "export_failed", err.Error())
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		httpError(w, http.StatusInternalServerError, "export_failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func writeExportJSON(w http.ResponseWriter, filename string, doc exportDocument) {
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		httpError(w, http.StatusInternalServerError, "export_failed", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}
