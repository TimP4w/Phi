package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func logOneInfoLine(t *testing.T, jsonMode bool) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "log.txt")
	logger := createLogger(Config{Level: InfoLevel, JSON: jsonMode, OutputPaths: []string{out}})
	logger.Info("hello")
	require.NoError(t, logger.Sync())
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	return string(data)
}

func TestJSONLoggerEmitsPlainLevel(t *testing.T) {
	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(logOneInfoLine(t, true)), &entry))

	assert.Equal(t, "INFO", entry["level"])
	assert.Equal(t, "hello", entry["msg"])
}

func TestConsoleLoggerKeepsColoredLevel(t *testing.T) {
	assert.Contains(t, logOneInfoLine(t, false), "\x1b[")
}
