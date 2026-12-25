// Installer engine: the fast toolchain pin check
package installer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writePinFixture builds a minimal tree the pin surface describes: go.mod
// pins 1.27.5 and every file internal/toolchain_pin_test.go reads agrees.
func writePinFixture(t *testing.T, dir string) {
	t.Helper()
	const name = "my-app"
	writeFile(t, filepath.Join(dir, "go.mod"),
		"module github.com/acme/"+name+"\n\ngo 1.27.5\n")
	writeFile(t, filepath.Join(dir, "cmd", "web", "main.go"), fixtureMainOK)
	writeFile(t, filepath.Join(dir, "internal", "toolchain_pin_test.go"),
		"package internal_test\n\nimport \"testing\"\n\n"+
			"func TestGoToolchainPinIsConsistent(t *testing.T) {\n"+
			"\tt.Fatal(\"the go test pin proof must not run on the fast path\")\n"+
			"}\n")
	writeFile(t, filepath.Join(dir, "bin", "install-go-toolchain.sh"),
		"#!/bin/sh\nVERSION=\"${GO_VERSION:-1.27.5}\"\n")
	writeFile(t, filepath.Join(dir, "Dockerfile"), "FROM golang:1.27.5-alpine AS builder\n")
	writeFile(t, filepath.Join(dir, "deploy", "Dockerfile.prod"), "FROM golang:1.27.5-alpine AS builder\n")
	writeFile(t, filepath.Join(dir, "skills", name+"-coding-standards", "SKILL.md"),
		"This skill requires **Go 1.27.5 or newer**.\n")
	writeFile(t, filepath.Join(dir, "AGENTS.md"), "Go 1.27 | Templ\n")
	writeFile(t, filepath.Join(dir, "README.md"), "language   Go 1.27\n")
	writeFile(t, filepath.Join(dir, "docs", "stack-layers.md"), "| Go 1.27 |\n")
	writeFile(t, filepath.Join(dir, "docs", "exception-to-go.md"), "Go 1.27 has none\n")
	writeFile(t, filepath.Join(dir, "scripts", "desktop-build.sh"), "error \"Install Go 1.27+\"\n")
}

// TestToolchainPinFastCheckCatchesDrift: the fast proof reads the pin surface
// instead of compiling TestGoToolchainPin, and must still see every drift the
// test sees — including in non-Go files — while skipping a tree without the
// pin surface at all.
func TestToolchainPinFastCheckCatchesDrift(t *testing.T) {
	t.Parallel()

	t.Run("consistent tree passes", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		if err := proveToolchainPinFast(dir); err != nil {
			t.Fatalf("fast pin check rejected a consistent tree: %v", err)
		}
	})

	t.Run("generated tree without internal surface skips", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/fixture\n\ngo 1.27\n")
		if err := proveToolchainPinFast(dir); err != nil {
			t.Fatalf("fast pin check failed on a tree without the pin surface: %v", err)
		}
	})

	t.Run("missing toolchain_pin_test surface skips", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		if err := os.Remove(filepath.Join(dir, "internal", "toolchain_pin_test.go")); err != nil {
			t.Fatalf("fixture: %v", err)
		}
		if err := proveToolchainPinFast(dir); err != nil {
			t.Fatalf("fast pin check failed without the pin test surface: %v", err)
		}
	})

	t.Run("broken pin in a non-go file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		writeFile(t, filepath.Join(dir, "deploy", "Dockerfile.prod"), "FROM golang:1.27.4-alpine AS builder\n")
		err := proveToolchainPinFast(dir)
		assertPinDrift(t, err, "deploy/Dockerfile.prod")
	})

	t.Run("stale minor claim in docs", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		writeFile(t, filepath.Join(dir, "README.md"), "language   Go 1.26\n")
		err := proveToolchainPinFast(dir)
		assertPinDrift(t, err, "README.md")
	})

	t.Run("rename left the skill directory behind", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		writeFile(t, filepath.Join(dir, "go.mod"), "module github.com/acme/renamed-app\n\ngo 1.27.5\n")
		err := proveToolchainPinFast(dir)
		assertPinDrift(t, err, "skills/renamed-app-coding-standards/SKILL.md")
	})

	t.Run("wired into the fast proof", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writePinFixture(t, dir)
		writeFile(t, filepath.Join(dir, "deploy", "Dockerfile.prod"), "FROM golang:1.27.4-alpine AS builder\n")
		var out bytes.Buffer
		err := proveWithTempl(context.Background(), dir, false, false, &out)
		assertPinDrift(t, err, "deploy/Dockerfile.prod")
	})
}

func assertPinDrift(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("fast pin check passed although the pin surface drifted")
	}
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.code != 2 {
		t.Fatalf("want an ExitError with code 2, got %#v", err)
	}
	for _, want := range wants {
		if !strings.Contains(exitErr.msg, want) {
			t.Errorf("drift message does not name %q:\n%s", want, exitErr.msg)
		}
	}
}
