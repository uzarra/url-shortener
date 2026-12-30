package audit

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewEvent(t *testing.T) {
	before := time.Now().Unix()
	e := NewEvent(ActionShorten, "user-1", "https://example.com/long")
	after := time.Now().Unix()

	assert.Equal(t, ActionShorten, e.Action)
	assert.Equal(t, "user-1", e.UserID)
	assert.Equal(t, "https://example.com/long", e.URL)
	assert.GreaterOrEqual(t, e.TS, before)
	assert.LessOrEqual(t, e.TS, after)
}

func TestEvent_JSON(t *testing.T) {
	tests := []struct {
		name  string
		event Event
		want  string
	}{
		{
			name:  "shorten with user id",
			event: Event{TS: 12345678, Action: ActionShorten, UserID: "12315134", URL: "https://mylongdomain.com/my/long/path/"},
			want:  `{"ts":12345678,"action":"shorten","user_id":"12315134","url":"https://mylongdomain.com/my/long/path/"}`,
		},
		{
			name:  "follow without user id",
			event: Event{TS: 12345678, Action: ActionFollow, URL: "https://mylongdomain.com/"},
			want:  `{"ts":12345678,"action":"follow","url":"https://mylongdomain.com/"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.event)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(data))
		})
	}
}
