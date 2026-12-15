package ragcases

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/luannt2002/eais/observability/traces"
)

func LoadFailureProbes(path string) ([]SemanticProbe, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read failures %s: %w", path, err)
	}
	defer f.Close()
	seen := make(map[string]struct{})
	var out []SemanticProbe
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec traces.FailureRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("parse failure record in %s: %w", path, err)
		}
		q := strings.TrimSpace(rec.Question)
		if q == "" {
			continue
		}
		if _, dup := seen[q]; dup {
			continue
		}
		seen[q] = struct{}{}
		out = append(out, SemanticProbe{
			Category: "failure_flywheel",
			Query:    q,
		})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan failures %s: %w", path, err)
	}
	return out, nil
}
