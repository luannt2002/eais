package chatbot

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/core/policy"
	chatbothttp "github.com/luannt2002/eais/modules/chatbot/http"
)

type Module struct {
	svc *chatbothttp.Service
}

func New() *Module {
	return &Module{svc: chatbothttp.NewService()}
}

func (m *Module) Name() string {
	return module.NameChatbot
}

func (m *Module) Capabilities() []string {
	return []string{policy.CapDocumentsManage, policy.CapWorkspacesManage, policy.CapAgentsManage}
}

func (m *Module) Migrations() fs.FS {
	return nil
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		Name:  module.NameChatbot,
		Label: "Trợ lý Hỏi đáp & Bảng giá",
		Routes: []string{
			"/v1/ask",
			"/v1/ask/stream",
			"/v1/rooms/{room_id}/context",
			"/v1/rooms/{room_id}/summarize",
			"/v1/evidence",
			"/v1/mcp",
			"/v1/channels/status",
			"/v1/channels/config",
			"/v1/chatbot/pricing/entries",
			"/v1/chatbot/pricing/import",
			"/v1/chatbot/pricing/dry-run",
			"/v1/chatbot/pricing/resolve",
			"/v1/chatbot/pricing/rollback",
			"/v1/chatbot/handoffs",
			"/v1/chatbot/gaps",
		},
		NavItems: []module.NavItem{
			{
				ID:           "workspaces",
				Label:        "Không gian & Trợ lý",
				Path:         "/workspaces",
				Icon:         "Bot",
				RequiredCaps: []string{policy.CapWorkspacesManage, policy.CapAgentsManage, policy.CapDocumentsManage},
			},
			{
				ID:    "sales-hub",
				Label: "Trung tâm Bán hàng",
				Path:  "/sales-hub",
				Icon:  "Store",
			},
		},
		RequiredCaps: []string{policy.CapWorkspacesManage, policy.CapAgentsManage},
	}
}

func (m *Module) RegisterRoutes(mux *http.ServeMux, deps module.CoreDeps) error {
	if m.svc == nil {
		m.svc = chatbothttp.NewService()
	}
	m.svc.RegisterRoutes(mux, deps)
	return nil
}

func (m *Module) HealthCheck(_ context.Context) error {
	return nil
}

var _ module.Module = (*Module)(nil)
