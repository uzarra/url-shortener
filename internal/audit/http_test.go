package audit

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type receivedRequest struct {
	method      string
	contentType string
	body        []byte
}

func TestHTTPObserver_SendsEventViaPOST(t *testing.T) {
	received := make(chan receivedRequest, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- receivedRequest{method: r.Method, contentType: r.Header.Get("Content-Type"), body: body}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	e := Event{TS: 12345678, Action: ActionShorten, UserID: "12315134", URL: "https://mylongdomain.com/my/long/path/"}
	require.NoError(t, NewHTTPObserver(srv.URL).Notify(context.Background(), e))

	req := <-received
	assert.Equal(t, http.MethodPost, req.method)
	assert.Equal(t, "application/json", req.contentType)
	var got Event
	require.NoError(t, json.Unmarshal(req.body, &got))
	assert.Equal(t, e, got)
}

func TestHTTPObserver_StatusCodes(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{name: "200 ok", status: http.StatusOK},
		{name: "201 created", status: http.StatusCreated},
		{name: "202 accepted", status: http.StatusAccepted},
		{name: "204 no content", status: http.StatusNoContent},
		{name: "400 bad request", status: http.StatusBadRequest, wantErr: true},
		{name: "500 internal error", status: http.StatusInternalServerError, wantErr: true},
		{name: "503 unavailable", status: http.StatusServiceUnavailable, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			err := NewHTTPObserver(srv.URL).Notify(context.Background(), Event{TS: 1, Action: ActionFollow, URL: "https://a.kz"})
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestHTTPObserver_ReceiverUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()

	err := NewHTTPObserver(url).Notify(context.Background(), Event{TS: 1, Action: ActionFollow, URL: "https://a.kz"})
	assert.Error(t, err)
}

func TestHTTPObserver_RespectsContextDeadline(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := NewHTTPObserver(srv.URL).Notify(ctx, Event{TS: 1, Action: ActionFollow, URL: "https://a.kz"})
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), time.Second)
}
