package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/scope"
)

func TestPrintUsage(t *testing.T) {
	// given a release or dev version, when usage is printed, then it shows
	// the version and docs links (why: --help is where users look for the
	// docs)
	tests := []struct {
		name       string
		version    string
		wantParts  []string
		wantAbsent []string
	}{
		{
			name:    "given release version, when usage printed, then shows version and the docs site links (why: --help is where users look for the docs)",
			version: "v1.2.3",
			wantParts: []string{
				"hobnob v1.2.3",
				"--version",
				"https://jakesmd.github.io/hobnob/docs/guide/",
				"https://jakesmd.github.io/hobnob/docs/reference/",
				"What do you make of hobnob? https://github.com/jakesmd/hobnob/discussions",
			},
			wantAbsent: []string{"hobnob dev"},
		},
		{
			name:    "given empty version (dev build), when usage printed, then shows dev and the docs site links (why: dev builds still need a way to the docs)",
			version: "",
			wantParts: []string{
				"hobnob dev",
				"--version",
				"https://jakesmd.github.io/hobnob/docs/guide/",
			},
			wantAbsent: []string{"hobnob v"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer

			// Act
			PrintUsage(&buf, test.version)

			// Assert
			output := buf.String()
			for _, want := range test.wantParts {
				if !strings.Contains(output, want) {
					t.Errorf("output missing %q\ngot:\n%s", want, output)
				}
			}
			for _, absent := range test.wantAbsent {
				if strings.Contains(output, absent) {
					t.Errorf("output should not contain %q\ngot:\n%s", absent, output)
				}
			}
		})
	}
}

func TestPrintHelp(t *testing.T) {
	// given config with task info, when PrintHelp called, then output contains all flag docs and task descriptions (why: help output is the primary user reference)
	// Arrange
	cfg, err := config.ParseConfig("testdata/task_info.yml")
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	scope, _, err := scope.Load(context.Background(), cfg, map[string]string{"ANIMAL": "cat"}, "/tmp/invocation")
	if err != nil {
		t.Fatalf("scope error: %v", err)
	}
	var buf bytes.Buffer

	// Act
	if err := PrintHelp(cfg, scope, &buf, "v2.0.0"); err != nil {
		t.Fatalf("PrintHelp error: %v", err)
	}

	// Assert
	output := buf.String()
	if strings.Index(output, "Tasks\n") < strings.Index(output, "Docs\n") {
		t.Errorf("tasks should come last\n%s", output)
	}
	for _, want := range []string{
		"Usage\n",
		"hobnob [--file <path>] --list | --select | --help",
		"hobnob --demo | --setup | --version | --upgrade",
		"Flags\n",
		"Docs\n",
		"Tasks\n",
		"--file",
		"--list",
		"--help",
		"--no-input",
		"--version",
		"hobnob v2.0.0",
		"https://jakesmd.github.io/hobnob/docs/guide/",
		"  adopt",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("output missing %q\ngot:\n%s", want, output)
		}
	}
}
