package main

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestGatewayUnavailableLineNamesTheFailure(t *testing.T) {
	line := gatewayUnavailableLine(testMessages(), testLang(), errors.New("gateway boom"))
	if !strings.Contains(line, "gateway boom") {
		t.Fatalf("unavailable line should carry the failure, got %q", line)
	}
}

func TestBuildGatewaysStaysSilentWithoutGateway(t *testing.T) {
	var built builtGateways
	out := captureStderr(t, func() {
		built = buildGateways(context.Background())
	})
	if out != "" {
		t.Fatalf("CLI gateway build must print nothing without a gateway, got %q", out)
	}
	if len(built.sets) != 0 {
		t.Fatalf("no gateway should be built, got %d sets", len(built.sets))
	}
}

func captureStderr(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = writer
	captured := make(chan string)
	go func() {
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Error(err)
		}
		captured <- string(data)
	}()
	run()
	os.Stderr = saved
	closeQuietly(writer)
	out := <-captured
	closeQuietly(reader)
	return out
}
