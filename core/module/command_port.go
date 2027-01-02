package module

import (
	"context"
	"io/fs"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

type CommandRequest struct {
	CommandID  string `json:"command_id"`
	SubjectKey string `json:"subject_key"`
	Metric     string `json:"metric"`
	Day        string `json:"day"`
}

type CommandToolInfo struct {
	Name       string
	Capability string
	Metrics    []string
}

type CommandExecution struct {
	HTTPStatus int
	Payload    any
	TraceID    string
	Cause      error
	Record     any
}

type CommandPipeline interface {
	Run(ctx context.Context, pr contracts.Principal, req CommandRequest, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64) CommandExecution
	Malformed(pr contracts.Principal, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64, badFields ...string) CommandExecution
}

type CommandBundle struct {
	Names     []string
	Tools     map[string]CommandToolInfo
	Pipelines map[string]CommandPipeline
}

type CommandBuildInput struct {
	FS          fs.FS
	Label       string
	Tenant      string
	Location    *time.Location
	Policy      policy.Policy
	Catalog     any
	Facts       any
	Directory   any
	Store       any
	PackVersion string
	CodeVersion string
	Now         func() time.Time
}

type CommandLoader func(in CommandBuildInput) (CommandBundle, error)

var (
	cmdLoaderMu sync.RWMutex
	cmdLoader   CommandLoader
)

func RegisterCommandLoader(fn CommandLoader) {
	cmdLoaderMu.Lock()
	cmdLoader = fn
	cmdLoaderMu.Unlock()
}

func LoadCommands(in CommandBuildInput) (CommandBundle, bool, error) {
	cmdLoaderMu.RLock()
	fn := cmdLoader
	cmdLoaderMu.RUnlock()
	if fn == nil {
		return CommandBundle{}, false, nil
	}
	b, err := fn(in)
	return b, true, err
}
