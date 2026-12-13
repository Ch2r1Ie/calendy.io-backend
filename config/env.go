package config

import (
	"os"
	"strings"
)

func IsLocalEnv() bool {
	return strings.EqualFold(os.Getenv("ENV"), "local")
}
