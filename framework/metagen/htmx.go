package metagen

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const htmxAfterSettleHeader = "HX-Trigger-After-Settle"

func BuildHTMXPatch(meta Metadata) (Patch, error) {
	normalized := Normalize(meta)
	title, headHTML, err := renderManagedHead(normalized, false)
	if err != nil {
		return Patch{}, err
	}

	return Patch{
		Title: title,
		Head:  headHTML,
	}, nil
}

func WriteHTMXHeaders(w http.ResponseWriter, patch Patch) error {
	if w == nil {
		return nil
	}

	header := w.Header()
	encoded, err := encodeHTMXEvents(header.Values(htmxAfterSettleHeader), patch)
	if err != nil {
		return fmt.Errorf("marshal htmx metadata patch: %w", err)
	}
	header.Set(htmxAfterSettleHeader, string(encoded))
	return nil
}

func encodeHTMXEvents(fields []string, patch Patch) ([]byte, error) {
	if len(fields) == 0 {
		return json.Marshal(map[string]Patch{HTMXPatchEvent: patch})
	}
	events := make(map[string]any)
	for _, field := range fields {
		mergeHTMXEvents(events, field)
	}
	events[HTMXPatchEvent] = patch
	return json.Marshal(events)
}

func mergeHTMXEvents(events map[string]any, field string) {
	field = strings.TrimSpace(field)
	if strings.HasPrefix(field, "{") {
		var details map[string]json.RawMessage
		if err := json.Unmarshal([]byte(field), &details); err != nil {
			return
		}
		for name, detail := range details {
			events[name] = detail
		}
		return
	}

	// HTMX also accepts comma-separated event names without details.
	for name := range strings.SplitSeq(field, ",") {
		if name = strings.TrimSpace(name); name != "" {
			events[name] = struct{}{}
		}
	}
}
