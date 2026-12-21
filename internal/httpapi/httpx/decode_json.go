package httpx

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

func InputErr(msg string) error {
	return contracts.Errorf(contracts.FaultInput, msg)
}

func DecodeJSONBody(body io.Reader, limit int64, dst any) error {
	dec := json.NewDecoder(io.LimitReader(body, limit+1))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("JSON không hợp lệ: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("JSON không hợp lệ: dư dữ liệu sau đối tượng")
	}
	return nil
}

func DecodeStrict(w http.ResponseWriter, r *http.Request, req any, fields string, limit int64) (int, error) {
	_, status, err := ReadStrictJSONBody(w, r, req, fields, limit)
	return status, err
}

func ReadStrictJSONBody(w http.ResponseWriter, r *http.Request, req any, fields string, limit int64) ([]byte, int, error) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, http.StatusUnsupportedMediaType, InputErr("Content-Type phải là application/json")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, http.StatusRequestEntityTooLarge, InputErr(fmt.Sprintf("thân yêu cầu quá %d byte", limit))
		}
		return nil, http.StatusBadRequest, InputErr("thân yêu cầu không đọc được: " + err.Error())
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(req); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, http.StatusBadRequest, InputErr("thân yêu cầu rỗng")
		}
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			return nil, http.StatusBadRequest, InputErr(unknownFieldMessage(strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`), fields))
		}
		return nil, http.StatusBadRequest, InputErr("thân yêu cầu không phải JSON hợp lệ: " + err.Error())
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, http.StatusBadRequest, InputErr("thân yêu cầu có nội dung thừa sau đối tượng JSON")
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
