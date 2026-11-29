package types

import (
	"errors"
	"testing"
)

func TestParseMode(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedResult Mode
		expectedError  error
	}{
		{name: "auto", input: "auto", expectedResult: ModeAuto, expectedError: nil},
		{name: "replace", input: "replace", expectedResult: ModeReplace, expectedError: nil},
		{name: "inject", input: "inject", expectedResult: ModeInject, expectedError: nil},
		{name: "case_insensitive", input: "INJECT", expectedResult: ModeInject, expectedError: nil},
		{name: "invalid_mode", input: "append", expectedResult: "", expectedError: ErrInvalidMode},
		{name: "empty_mode", input: "", expectedResult: "", expectedError: ErrInvalidMode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseMode(tt.input)
			if !errors.Is(err, tt.expectedError) {
				t.Errorf("error: got %v, want %v", err, tt.expectedError)
			}
			if got != tt.expectedResult {
				t.Errorf("result: got %q, want %q", got, tt.expectedResult)
			}
		})
	}
}

func TestParseEngine(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		expectedResult EngineKind
		expectedError  error
	}{
		{name: "auto", input: "auto", expectedResult: EngineAuto, expectedError: nil},
		{name: "jsonrpc", input: "jsonrpc", expectedResult: EngineJSONRPC, expectedError: nil},
		{name: "build", input: "build", expectedResult: EngineBuild, expectedError: nil},
		{name: "case_insensitive", input: "JsonRPC", expectedResult: EngineJSONRPC, expectedError: nil},
		{name: "invalid_engine", input: "docker", expectedResult: "", expectedError: ErrInvalidEngine},
		{name: "empty_engine", input: "", expectedResult: "", expectedError: ErrInvalidEngine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseEngine(tt.input)
			if !errors.Is(err, tt.expectedError) {
				t.Errorf("error: got %v, want %v", err, tt.expectedError)
			}
			if got != tt.expectedResult {
				t.Errorf("result: got %q, want %q", got, tt.expectedResult)
			}
		})
	}
}
