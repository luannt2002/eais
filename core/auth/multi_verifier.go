package auth

import "fmt"

type multiTokenVerifier struct {
	verifiers []TokenVerifier
}

func NewMultiTokenVerifier(verifiers ...TokenVerifier) TokenVerifier {
	var clean []TokenVerifier
	for _, v := range verifiers {
		if v != nil {
			clean = append(clean, v)
		}
	}
	if len(clean) == 0 {
		return nil
	}
	if len(clean) == 1 {
		return clean[0]
	}
	return &multiTokenVerifier{verifiers: clean}
}

func (m *multiTokenVerifier) Verify(token string) (TokenClaims, error) {
	var lastErr error
	for _, v := range m.verifiers {
		claims, err := v.Verify(token)
		if err == nil {
			return claims, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return TokenClaims{}, lastErr
	}
	return TokenClaims{}, fmt.Errorf("%w: no token verifier configured", ErrUnauthenticated)
}
