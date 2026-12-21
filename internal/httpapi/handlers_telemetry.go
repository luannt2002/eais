package httpapi

import (
	"net/http"

	"github.com/luannt2002/eais/core/contracts"
)

func (s *server) telemetryExport(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	app, ok := s.appFor(pr)
	if !ok || app.Telemetry == nil {
		writeJSON(w, http.StatusNotFound, errBody{Error: "telemetry chưa bật (EAIS_ENABLE_TELEMETRY)", Fault: contracts.FaultCode})
		return
	}
	raw, err := app.Telemetry.Export()
	if err != nil {
		s.briefFail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
