package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

func inputErr(msg string) error { return contracts.Errorf(contracts.FaultInput, msg) }

func decodeAsk(w http.ResponseWriter, r *http.Request) (askRequest, int, error) {
	var req askRequest
	raw, status, err := readStrictJSONBody(w, r, &req, "text, conversation_id, message_id", maxAskMediaBody)
	if err != nil {
		return askRequest{}, status, err
	}
	if len(req.Attachments) == 0 && int64(len(raw)) > maxAskBody {
		return askRequest{}, http.StatusRequestEntityTooLarge, inputErr(fmt.Sprintf("thân yêu cầu quá %d byte", maxAskBody))
	}
	return req, 0, nil
}

func decodeStrict(w http.ResponseWriter, r *http.Request, req any, fields string) (int, error) {
	_, status, err := readStrictJSONBody(w, r, req, fields, maxAskBody)
	return status, err
}

func readStrictJSONBody(w http.ResponseWriter, r *http.Request, req any, fields string, limit int64) ([]byte, int, error) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, http.StatusUnsupportedMediaType, inputErr("Content-Type phải là application/json")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, http.StatusRequestEntityTooLarge, inputErr(fmt.Sprintf("thân yêu cầu quá %d byte", limit))
		}
		return nil, http.StatusBadRequest, inputErr("thân yêu cầu không đọc được: " + err.Error())
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, http.StatusBadRequest, inputErr("thân yêu cầu rỗng")
		}
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			return nil, http.StatusBadRequest, inputErr(unknownFieldMessage(strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`), fields))
		}
		return nil, http.StatusBadRequest, inputErr("thân yêu cầu không phải JSON hợp lệ: " + err.Error())
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, http.StatusBadRequest, inputErr("thân yêu cầu có nội dung thừa sau đối tượng JSON")
	}
	return raw, 0, nil
}

func unknownFieldMessage(name, fields string) string {
	lower := strings.ToLower(name)
	for _, k := range []string{"tenant", "principal", "role", "scope", "user", "token", "auth"} {
		if strings.Contains(lower, k) {
			return fmt.Sprintf("thân yêu cầu không được mang %q: tenant, principal, vai và phạm vi chỉ lấy từ token, không bao giờ từ thân", name)
		}
	}
	return fmt.Sprintf("trường lạ %q: thân chỉ nhận %s", name, fields)
}
