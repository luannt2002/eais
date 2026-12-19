package parse

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type stubBatchLayout struct {
	fn func(ctx context.Context, filename string, data []byte) (string, error)
}

func (s stubBatchLayout) ParseLayout(ctx context.Context, filename string, data []byte) (string, error) {
	return s.fn(ctx, filename, data)
}

func TestBatchLayoutParserSplitsLargeDocumentAndTracksProgress(t *testing.T) {
	var progress []int
	bp := &BatchLayoutParser{
		MaxBatchBytes: 10,
		Inner: stubBatchLayout{fn: func(_ context.Context, _ string, data []byte) (string, error) {
			return "# Section " + string(data), nil
		}},
		Splitter: func(_ context.Context, _ string, data []byte, maxBytes int) ([][]byte, error) {
			var out [][]byte
			for i := 0; i < len(data); i += maxBytes {
				end := min(len(data), i+maxBytes)
				out = append(out, data[i:end])
			}
			return out, nil
		},
		OnProgress: func(done, _ int) { progress = append(progress, done) },
	}

	out, err := bp.ParseLayout(context.Background(), "scan.pdf", []byte("0123456789abcdefghij12345"))
	if err != nil {
		t.Fatalf("ParseLayout failed: %v", err)
	}
	if !strings.Contains(out, "# Section 0123456789") || !strings.Contains(out, "# Section 12345") {
		t.Fatalf("unexpected combined markdown: %q", out)
	}
	if len(progress) != 3 || progress[2] != 3 {
		t.Fatalf("expected 3 progress ticks, got %v", progress)
	}

	singleDone, singleTotal := 0, 0
	bp.OnProgress = func(done, total int) { singleDone, singleTotal = done, total }
	smallOut, err := bp.ParseLayout(context.Background(), "small.pdf", []byte("tiny"))
	if err != nil || smallOut != "# Section tiny" || singleDone != 1 || singleTotal != 1 {
		t.Fatalf("unexpected single-batch result: out=%q done=%d/%d err=%v", smallOut, singleDone, singleTotal, err)
	}
}

func TestBatchLayoutParserFailClosedGuards(t *testing.T) {
	var nilBP *BatchLayoutParser
	if _, err := nilBP.ParseLayout(context.Background(), "a.pdf", []byte("x")); err == nil {
		t.Fatalf("expected error on nil parser")
	}
	bp := &BatchLayoutParser{
		MaxBatchBytes: 4,
		Inner: stubBatchLayout{fn: func(_ context.Context, _ string, _ []byte) (string, error) {
			return "ok", nil
		}},
	}
	if _, err := bp.ParseLayout(context.Background(), "a.pdf", nil); err == nil {
		t.Fatalf("expected error on empty input")
	}
	if _, err := bp.ParseLayout(context.Background(), "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected fail-closed error when oversized without splitter")
	}
	bp.Splitter = func(_ context.Context, _ string, _ []byte, _ int) ([][]byte, error) {
		return nil, errors.New("corrupt pdf")
	}
	if _, err := bp.ParseLayout(context.Background(), "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected splitter error to propagate")
	}
	bp.Splitter = func(_ context.Context, _ string, _ []byte, _ int) ([][]byte, error) {
		return nil, nil
	}
	if _, err := bp.ParseLayout(context.Background(), "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected error on zero batches")
	}
	bp.Splitter = func(_ context.Context, _ string, _ []byte, _ int) ([][]byte, error) {
		return [][]byte{[]byte("toolong")}, nil
	}
	if _, err := bp.ParseLayout(context.Background(), "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected error on oversized batch from splitter")
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	bp.Splitter = func(_ context.Context, _ string, _ []byte, _ int) ([][]byte, error) {
		return [][]byte{[]byte("ok")}, nil
	}
	if _, err := bp.ParseLayout(canceledCtx, "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected context cancellation error")
	}
	bp.Inner = stubBatchLayout{fn: func(_ context.Context, _ string, _ []byte) (string, error) {
		return "   ", nil
	}}
	if _, err := bp.ParseLayout(context.Background(), "big.pdf", []byte("0123456789")); err == nil {
		t.Fatalf("expected error when all batches return empty output")
	}
}
