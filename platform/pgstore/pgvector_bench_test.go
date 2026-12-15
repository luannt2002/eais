package pgstore

import "testing"

func BenchmarkFormatVectorLiteral1536(b *testing.B) {
	vec := make([]float32, 1536)
	for i := range vec {
		vec[i] = float32(i)*0.001 - 0.5
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FormatVectorLiteral(vec)
	}
}

func BenchmarkParseVectorLiteral1536(b *testing.B) {
	vec := make([]float32, 1536)
	for i := range vec {
		vec[i] = float32(i)*0.001 - 0.5
	}
	raw := FormatVectorLiteral(vec)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := ParseVectorLiteral(raw)
		if err != nil || len(out) != 1536 {
			b.Fatalf("unexpected parse: len=%d err=%v", len(out), err)
		}
	}
}
