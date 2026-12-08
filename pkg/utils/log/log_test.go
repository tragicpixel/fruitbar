package log

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestSetupLoggerWritesJSONToConfiguredFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	if err := SetupLogger(LoggerConfig{Level: InfoLevel, Format: JSONFormat, OutputFiles: []string{path}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = SetupLogger(LoggerConfig{Level: InfoLevel, WriteToStdOut: true}) })
	Info("configured output")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entry map[string]interface{}
	if err := json.Unmarshal(content, &entry); err != nil {
		t.Fatalf("invalid JSON log: %v", err)
	}
	if entry["msg"] != "configured output" || entry["level"] != "info" {
		t.Fatalf("wrong entry: %v", entry)
	}
}

func TestSetupLoggerRequiresOutput(t *testing.T) {
	if err := SetupLogger(LoggerConfig{Level: InfoLevel}); err == nil {
		t.Fatal("expected missing-output error")
	}
	if err := SetupLogger(LoggerConfig{Level: InfoLevel, Format: 99, WriteToStdOut: true}); err == nil {
		t.Fatal("expected invalid-format error")
	}
}

func TestLogLevelFiltersAndPanic(t *testing.T) {
	var buf bytes.Buffer
	logger := getLogger()
	logger.SetOutput(&buf)
	logger.SetFormatter(&logrus.TextFormatter{DisableTimestamp: true})
	SetLogLevel(WarnLevel)
	Info("hidden")
	Error("visible")
	if bytes.Contains(buf.Bytes(), []byte("hidden")) || !bytes.Contains(buf.Bytes(), []byte("visible")) {
		t.Fatalf("level filtering failed: %q", buf.String())
	}
	defer func() {
		if recover() == nil {
			t.Error("Panic should panic after logging")
		}
		if !bytes.Contains(buf.Bytes(), []byte("panic entry")) {
			t.Error("panic message was not written")
		}
	}()
	Panic("panic entry")
}

func TestConcurrentLoggerAccess(t *testing.T) {
	var workers sync.WaitGroup
	instances := make(chan *logrus.Logger, 20)
	for i := 0; i < 20; i++ {
		workers.Add(1)
		go func() { defer workers.Done(); instances <- getLogger() }()
	}
	workers.Wait()
	close(instances)
	first := getLogger()
	for instance := range instances {
		if instance != first {
			t.Fatal("multiple logger instances")
		}
	}
}
