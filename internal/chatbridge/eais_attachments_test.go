package chatbridge

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEAISAnswererForwardsAttachments(t *testing.T) {
	var got struct {
		Text        string           `json:"text"`
		Attachments []eaisAttachment `json:"attachments"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answer":"ok","trace_id":"tr-1"}`))
	}))
	defer srv.Close()

	cfg := config{
		Mode:             "eais",
		EAISURL:          srv.URL,
		EAISToken:        "tok",
		ConvPrefix:       "room",
		QueueSize:        4,
		MaxInflight:      1,
		ImageMaxBytes:    1024,
		FileMaxBytes:     1024,
		ImageMaxInflight: 1,
		ImageRefReply:    "no-image",
		ImageRooms:       map[string]bool{"42": true},
		FileRooms:        map[string]bool{"42": true},
	}
	b := newBridge(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer b.stop()

	in := inbound{
		ConversationID: "42",
		MessageID:      "m-1",
		Question:       "xem ảnh hóa đơn này giúp mình",
		SentAt:         time.Now(),
		Attachments: []attachment{
			{Kind: "image", URL: "https://cdn.example.com/inv.png"},
			{Kind: "file", URL: "https://cdn.example.com/spec.pdf", FileName: "spec.pdf", MimeType: "application/pdf"},
		},
	}

	ans := b.answererFor(in)
	if _, ok := ans.(*eaisAnswerer); !ok {
		t.Fatalf("expected *eaisAnswerer, got %T", ans)
	}
	text, traceID, err := ans.ask(context.Background(), in)
	if err != nil {
		t.Fatalf("ask: %v", err)
	}
	if text != "ok" || traceID != "tr-1" {
		t.Fatalf("unexpected reply: %q %q", text, traceID)
	}
	if len(got.Attachments) != 2 || got.Attachments[0].Kind != "image" || got.Attachments[1].Kind != "file" {
		t.Fatalf("unexpected forwarded attachments: %+v", got.Attachments)
	}
}
