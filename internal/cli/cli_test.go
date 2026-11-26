package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"search_engine_go/internal/cli"
)

func TestCLIVersionAndHelp(t *testing.T) {
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	c := cli.New()
	c.Out = out
	c.Err = errOut

	// Test Version
	err := c.Execute([]string{"version"})
	if err != nil {
		t.Fatalf("unexpected error on version: %v", err)
	}
	if !strings.Contains(out.String(), "GoSearch") {
		t.Errorf("expected version output to contain 'GoSearch', got %q", out.String())
	}

	// Test Help
	out.Reset()
	err = c.Execute([]string{"help"})
	if err != nil {
		t.Fatalf("unexpected error on help: %v", err)
	}
	if !strings.Contains(out.String(), "Available Commands:") {
		t.Errorf("expected help output to describe commands, got %q", out.String())
	}
}

func TestCLIFallbackToDefault(t *testing.T) {
	c := cli.New()
	var capturedOpts cli.ServerOptions
	called := false

	c.StartServerFn = func(opts cli.ServerOptions) error {
		called = true
		capturedOpts = opts
		return nil
	}

	// 1. Calling with no args defaults to run with 8080
	err := c.Execute([]string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected StartServerFn to be invoked")
	}
	if capturedOpts.Port != 8080 {
		t.Errorf("expected default port 8080, got %d", capturedOpts.Port)
	}

	// 2. Calling with legacy flags without subcommand
	called = false
	err = c.Execute([]string{"-port", "9090", "-data-dir", "./custom-data", "-no-dynamic"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected StartServerFn to be invoked")
	}
	if capturedOpts.Port != 9090 {
		t.Errorf("expected port 9090, got %d", capturedOpts.Port)
	}
	if capturedOpts.DataDir != "./custom-data" {
		t.Errorf("expected data-dir './custom-data', got %q", capturedOpts.DataDir)
	}
	if !capturedOpts.DisableDynamic {
		t.Errorf("expected DisableDynamic to be true")
	}

	// 3. Explicit 'run' subcommand
	called = false
	err = c.Execute([]string{"run", "-port", "7070"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedOpts.Port != 7070 {
		t.Errorf("expected port 7070, got %d", capturedOpts.Port)
	}
}

func TestCLIUnknownCommand(t *testing.T) {
	c := cli.New()
	c.Out = &bytes.Buffer{}
	c.Err = &bytes.Buffer{}

	err := c.Execute([]string{"foobar"})
	if err == nil {
		t.Fatal("expected error on unknown command, got nil")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("expected 'unknown command' in error message, got %v", err)
	}
}
