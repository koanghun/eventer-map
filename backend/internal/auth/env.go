package auth

import (
	"os"
	"strings"
)

// IsLocalEnv reports local non-Lambda development (ENV empty or "local"), where
// dev-only fallbacks are allowed. Everything else must fail closed.
func IsLocalEnv() bool {
	env := strings.TrimSpace(os.Getenv("ENV"))
	return (env == "" || env == "local") && os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == ""
}
