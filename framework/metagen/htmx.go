package metagen

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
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
	header.Set(htmxAfterSettleHeader, htmxHeaderValue(encoded))
	return nil
}

// XMLHttpRequest exposes header bytes as individual characters. Use JSON's
// UTF-16 escapes for text outside printable ASCII, including surrogate pairs.
func htmxHeaderValue(data []byte) string {
	var out strings.Builder
	start := 0
	for i := 0; i < len(data); {
		if data[i] < 0x7f {
			i++
			continue
		}
		if start == 0 {
			// Allow for two-byte UTF-8 characters expanding to six-byte escapes.
			out.Grow(len(data) + 4*(len(data)-utf8.RuneCount(data)))
		}
		out.Write(data[start:i])
		r, size := utf8.DecodeRune(data[i:])
		var pair [2]uint16
		for _, u := range utf16.AppendRune(pair[:0], r) {
			escape := [6]byte{'\\', 'u'}
			hex.Encode(escape[2:], []byte{byte(u >> 8), byte(u)})
			out.Write(escape[:])
		}
		i += size
		start = i
	}
	if start == 0 {
		return string(data)
	}
	out.Write(data[start:])
	return out.String()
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
