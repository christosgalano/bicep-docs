package template

import (
	"os"
	"strings"
	"testing"
)

func TestBuildBicepTemplate(t *testing.T) {
	type args struct {
		bicepFile string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{
			name: "valid_file",
			args: args{
				bicepFile: "./testdata/basic.bicep",
			},
			wantErr: false,
		},
		{
			name: "invalid_file",
			args: args{
				bicepFile: "./testdata/invalid.bicep",
			},
			wantErr: true,
		},
		{
			name: "non_existent_file",
			args: args{
				bicepFile: "./testdata/non_existent.bicep",
			},
			wantErr: true,
		},
		{
			name: "invalid_file_extension",
			args: args{
				bicepFile: "./testdata/main.md",
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := BuildBicepTemplate(tt.args.bicepFile)
			if (err != nil) != tt.wantErr {
				t.Fatalf("BuildBicepTemplate() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil {
				if err := os.Remove(path); err == nil {
					t.Fatalf("BuildBicepTemplate() did create file %s", path)
				}
			} else {
				if err := os.Remove(path); err != nil {
					t.Fatalf("BuildBicepTemplate() did not create file %s", path)
				}
			}
		})
	}
}

func Test_commandExists(t *testing.T) {
	type args struct {
		cmd string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "ls",
			args: args{
				cmd: "ls",
			},
			want: true,
		},
		{
			name: "non_existent_command",
			args: args{
				cmd: "some-non-existent-command",
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandExists(tt.args.cmd); got != tt.want {
				t.Fatalf("commandExists() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_extractErrors(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   string
	}{
		{
			name:   "multiple_errors",
			stderr: "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Error BCP033: second\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Error BCP033: second",
		},
		{
			name:   "errors_mixed_with_warnings",
			stderr: "a.bicep(1,1) : Error BCP057: first\na.bicep(2,1) : Warning no-unused-params: unused\na.bicep(3,1) : Error BCP033: second\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(3,1) : Error BCP033: second",
		},
		{
			name:   "warning_mentioning_error_excluded",
			stderr: "a.bicep(1,1) : Warning retry-codes: ServerError is retried\na.bicep(2,1) : Error BCP057: real\n",
			want:   "a.bicep(2,1) : Error BCP057: real",
		},
		{
			name:   "no_error_lines_returns_full_stderr",
			stderr: "  something went wrong\nsecond line\n",
			want:   "something went wrong\nsecond line",
		},
		{
			name:   "empty_stderr",
			stderr: "",
			want:   "",
		},
		{
			name:   "crlf_line_endings",
			stderr: "a.bicep(1,1) : Error BCP057: first\r\na.bicep(2,1) : Warning x: w\r\na.bicep(3,1) : Error BCP033: second\r\n",
			want:   "a.bicep(1,1) : Error BCP057: first\na.bicep(3,1) : Error BCP033: second",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractErrors(tt.stderr); got != tt.want {
				t.Errorf("extractErrors() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuildBicepTemplate_MultipleDiagnostics(t *testing.T) {
	tests := []struct {
		name          string
		bicepFile     string
		wantSubstring []string
	}{
		{
			name:          "reports_all_error_codes",
			bicepFile:     "./testdata/multiple_errors.bicep",
			wantSubstring: []string{"BCP057", "BCP033"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := BuildBicepTemplate(tt.bicepFile)
			if err == nil {
				_ = os.Remove(path)
				t.Fatal("BuildBicepTemplate() expected error, got nil")
			}
			for _, sub := range tt.wantSubstring {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("error %q does not contain %q", err.Error(), sub)
				}
			}
			if strings.Contains(err.Error(), "Warning") {
				t.Errorf("error %q should not contain warnings", err.Error())
			}
		})
	}
}
