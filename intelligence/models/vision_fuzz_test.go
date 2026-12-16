package models

import (
	"encoding/json"
	"testing"
)

func FuzzInspectRawImageBytesAndRecoverModelJSON(f *testing.F) {
	f.Add([]byte("not-an-image"), "```json\n{\"a\":1,}\n```")
	f.Add([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), "prefix {\"doc_type\":\"invoice\",\"confidence\":\"high\",} suffix")
	f.Add([]byte{}, "broken { json [")
	f.Fuzz(func(t *testing.T, rawImg []byte, rawText string) {
		facts, err := InspectRawImageBytes(rawImg)
		if err == nil {
			if facts.Width < minVisionImageDim || facts.Height < minVisionImageDim || facts.SHA256 == "" {
				t.Fatalf("InspectRawImageBytes accepted invalid facts: %+v", facts)
			}
		}
		recovered, ok := RecoverModelJSON(rawText)
		if ok && !json.Valid([]byte(recovered)) {
			t.Fatalf("RecoverModelJSON returned ok=true for invalid JSON: %q", recovered)
		}
	})
}
