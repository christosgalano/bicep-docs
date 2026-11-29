package template

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeModeEnv); mode != "" {
		os.Exit(runFakeBicep(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}
