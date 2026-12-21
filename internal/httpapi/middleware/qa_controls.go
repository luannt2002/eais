package middleware

func QAControlsEnabled(getenv func(string) string) bool {
	switch getenv("EAIS_QA_CONTROLS") {
	case "1", "true":
		return getenv("EAIS_ENV") != "prod" && getenv("EAIS_ENV") != "production"
	}
	return false
}
