package template

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// BuildBicepTemplate compiles a Bicep file into an ARM template, stored in the temporary directory.
// It checks for the 'bicep' or 'az' commands to perform the build.
// The function returns the path to the generated ARM template file, or an error if the build fails or the necessary commands are not found.
func BuildBicepTemplate(bicepFile string) (string, error) {
	// Validate file extension
	basename := filepath.Base(bicepFile)
	filename := strings.TrimSuffix(basename, filepath.Ext(basename))
	extension := filepath.Ext(basename)
	if extension != ".bicep" {
		return "", fmt.Errorf("file extension must be '.bicep'")
	}

	// ARM template file path
	tmp := os.TempDir()
	armFile := filepath.Join(tmp, fmt.Sprintf("%s_%s.json", filename, uuid.New().String()))

	// Build Bicep template into an ARM template
	// 1. If 'bicep' exists, run 'bicep build'
	// 2. If 'bicep' does not exist, check if 'az' exists
	// 3. If 'az' exists, run 'az bicep build'
	// 4. If 'az' does not exist, return an error
	var cmd *exec.Cmd
	switch {
	case commandExists("bicep"):
		cmd = exec.Command("bicep", "build", bicepFile, "--outfile", armFile)
	case commandExists("az"):
		cmd = exec.Command("az", "bicep", "build", "--file", bicepFile, "--outfile", armFile)
	default:
		return "", fmt.Errorf("error processing %s: neither 'bicep' nor 'az' commands were found", bicepFile)
	}

	// Run the command and handle any errors
	if err := runCommand(cmd); err != nil {
		return "", err
	}

	return armFile, nil
}

// commandExists checks if a command exists in the system's PATH.
// It returns true if the command exists, otherwise false.
func commandExists(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}

// runCommand executes the given command and returns an error if the command fails.
// The error contains every diagnostic error reported on stderr, or the full stderr if none are labeled as errors.
func runCommand(cmd *exec.Cmd) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if msg := extractErrors(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return fmt.Errorf("failed to run command: %w", err)
	}

	return nil
}

// extractErrors returns every line of stderr containing "Error" (excluding warning diagnostics whose message
// merely mentions "Error"), trimmed and joined by newlines in original order.
// If no line contains "Error", the full trimmed stderr is returned. Empty stderr yields an empty string.
func extractErrors(stderr string) string {
	lines := strings.Split(stderr, "\n")
	errorLines := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Error") && !strings.Contains(line, ": Warning ") {
			errorLines = append(errorLines, line)
		}
	}
	if len(errorLines) == 0 {
		return strings.TrimSpace(strings.ReplaceAll(stderr, "\r\n", "\n"))
	}
	return strings.Join(errorLines, "\n")
}
