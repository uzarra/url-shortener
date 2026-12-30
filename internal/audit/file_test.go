package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	require.NoError(t, sc.Err())
	return lines
}

func TestFileObserver_WritesJSONLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	o, err := NewFileObserver(path)
	require.NoError(t, err)

	events := []Event{
		{TS: 1, Action: ActionShorten, UserID: "u1", URL: "https://a.kz"},
		{TS: 2, Action: ActionFollow, URL: "https://b.kz"},
	}
	for _, e := range events {
		require.NoError(t, o.Notify(context.Background(), e))
	}
	require.NoError(t, o.Close())

	lines := readLines(t, path)
	require.Len(t, lines, len(events))
	for i, line := range lines {
		var got Event
		require.NoError(t, json.Unmarshal([]byte(line), &got))
		assert.Equal(t, events[i], got)
	}
}

func TestFileObserver_AppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	require.NoError(t, os.WriteFile(path, []byte("existing line\n"), 0o644))

	o, err := NewFileObserver(path)
	require.NoError(t, err)
	require.NoError(t, o.Notify(context.Background(), Event{TS: 1, Action: ActionShorten, URL: "https://a.kz"}))
	require.NoError(t, o.Close())

	o, err = NewFileObserver(path)
	require.NoError(t, err)
	require.NoError(t, o.Notify(context.Background(), Event{TS: 2, Action: ActionFollow, URL: "https://a.kz"}))
	require.NoError(t, o.Close())

	lines := readLines(t, path)
	require.Len(t, lines, 3)
	assert.Equal(t, "existing line", lines[0])
	assert.Contains(t, lines[1], `"ts":1`)
	assert.Contains(t, lines[2], `"ts":2`)
}

func TestFileObserver_ConcurrentWritesKeepLinesIntact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	o, err := NewFileObserver(path)
	require.NoError(t, err)

	const workers, perWorker = 10, 50
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				assert.NoError(t, o.Notify(context.Background(), Event{TS: 1, Action: ActionShorten, URL: "https://" + strings.Repeat("a", 200) + ".kz"}))
			}
		})
	}
	wg.Wait()
	require.NoError(t, o.Close())

	lines := readLines(t, path)
	require.Len(t, lines, workers*perWorker)
	for _, line := range lines {
		var got Event
		require.NoError(t, json.Unmarshal([]byte(line), &got), "corrupted line: %q", line)
	}
}

func TestFileObserver_InvalidPath(t *testing.T) {
	_, err := NewFileObserver(filepath.Join(t.TempDir(), "missing-dir", "audit.log"))
	assert.Error(t, err)
}

func TestFileObserver_CancelledContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	o, err := NewFileObserver(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = o.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, o.Notify(ctx, Event{TS: 1, Action: ActionShorten, URL: "https://a.kz"}), context.Canceled)
	assert.Empty(t, readLines(t, path))
}

func TestFileObserver_NotifyAfterClose(t *testing.T) {
	o, err := NewFileObserver(filepath.Join(t.TempDir(), "audit.log"))
	require.NoError(t, err)
	require.NoError(t, o.Close())

	assert.Error(t, o.Notify(context.Background(), Event{TS: 1, Action: ActionShorten, URL: "https://a.kz"}))
}
