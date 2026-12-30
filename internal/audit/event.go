// Package audit delivers events about user actions to registered observers.
package audit

import "time"

// Action is the kind of an audited user action.
type Action string

// Audited actions.
const (
	// ActionShorten means that a URL was shortened.
	ActionShorten Action = "shorten"
	// ActionFollow means that a short URL was followed.
	ActionFollow Action = "follow"
)

// Event describes a single audited user action.
type Event struct {
	// TS is the event time as a Unix timestamp in seconds.
	TS int64 `json:"ts"`
	// Action is what the user did.
	Action Action `json:"action"`
	// UserID identifies the user; it is omitted from JSON if empty.
	UserID string `json:"user_id,omitempty"`
	// URL is the original URL the action applies to.
	URL string `json:"url"`
}

// NewEvent returns an Event that happened at the current time.
func NewEvent(action Action, userID, url string) Event {
	return Event{
		TS:     time.Now().Unix(),
		Action: action,
		UserID: userID,
		URL:    url,
	}
}
