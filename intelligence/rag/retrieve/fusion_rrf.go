package retrieve

type RankedChunk struct {
	ID        string
	ParentID  string
	Entity    string
	ChunkType string
	Content   string
	Score     float64
	Vector    []float32
}

const DefaultRRFK = 60

func RRFScore(rank, k int) float64 {
	if k <= 0 {
		k = DefaultRRFK
	}
	return 1.0 / float64(k+rank+1)
}
