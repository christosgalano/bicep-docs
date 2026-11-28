package cli

import (
	"errors"
	"testing"

	"github.com/christosgalano/bicep-docs/internal/types"
)

func Test_rootCmd_PreRunE_mode(t *testing.T) {
	tests := []struct {
		name          string
		mode          string
		expectedMode  types.Mode
		expectedError error
	}{
		{name: "default_auto", mode: "auto", expectedMode: types.ModeAuto, expectedError: nil},
		{name: "replace", mode: "replace", expectedMode: types.ModeReplace, expectedError: nil},
		{name: "inject", mode: "inject", expectedMode: types.ModeInject, expectedError: nil},
		{name: "invalid_mode", mode: "append", expectedMode: "", expectedError: types.ErrInvalidMode},
	}

	origMode, origParsed := mode, parsedMode
	t.Cleanup(func() { mode, parsedMode = origMode, origParsed })

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode, parsedMode = tt.mode, ""
			err := rootCmd.PreRunE(rootCmd, nil)
			if !errors.Is(err, tt.expectedError) {
				t.Fatalf("error: got %v, want %v", err, tt.expectedError)
			}
			if parsedMode != tt.expectedMode {
				t.Errorf("mode: got %q, want %q", parsedMode, tt.expectedMode)
			}
		})
	}
}

func Test_rootCmd_mode_flag_default(t *testing.T) {
	f := rootCmd.Flags().Lookup("mode")
	if f == nil {
		t.Fatal("flag --mode not registered")
	}
	if f.DefValue != string(types.ModeAuto) {
		t.Errorf("default: got %q, want %q", f.DefValue, types.ModeAuto)
	}
	if rootCmd.Flags().Lookup("no-title") == nil {
		t.Error("flag --no-title not registered")
	}
}
