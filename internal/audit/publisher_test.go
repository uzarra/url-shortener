package audit

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeObserver struct {
	mu          sync.Mutex
	events      []Event
	err         error
	started     chan struct{}
	release     chan struct{}
	hadDeadline bool
}

func (f *fakeObserver) Notify(ctx context.Context, e Event) error {
	if f.started != nil {
		f.started <- struct{}{}
	}
	if f.release != nil {
		<-f.release
	}
	_, hasDeadline := ctx.Deadline()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	f.hadDeadline = hasDeadline
	return f.err
}

func (f *fakeObserver) snapshot() []Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Event(nil), f.events...)
}

func testEvent(url string) Event {
	return Event{TS: 1, Action: ActionShorten, UserID: "u1", URL: url}
}

func TestPublisher_DeliversToAllObservers(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	first, second := &fakeObserver{}, &fakeObserver{}
	p.Register(first)
	p.Register(second)

	events := []Event{testEvent("https://a.kz"), testEvent("https://b.kz")}
	for _, e := range events {
		p.Publish(e)
	}
	p.Close()

	assert.Equal(t, events, first.snapshot())
	assert.Equal(t, events, second.snapshot())
}

func TestPublisher_FailingObserverDoesNotAffectOthers(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	failing := &fakeObserver{err: errors.New("receiver unavailable")}
	healthy := &fakeObserver{}
	p.Register(failing)
	p.Register(healthy)

	e := testEvent("https://a.kz")
	p.Publish(e)
	p.Close()

	assert.Equal(t, []Event{e}, failing.snapshot())
	assert.Equal(t, []Event{e}, healthy.snapshot())
}

func TestPublisher_NotifyContextHasDeadline(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	o := &fakeObserver{}
	p.Register(o)

	p.Publish(testEvent("https://a.kz"))
	p.Close()

	o.mu.Lock()
	defer o.mu.Unlock()
	assert.True(t, o.hadDeadline, "observer must be notified with a bounded context")
}

func TestPublisher_WithoutObservers(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	p.Publish(testEvent("https://a.kz"))
	p.Close()
}

func TestPublisher_CloseDrainsQueue(t *testing.T) {
	const n = 50
	p := NewPublisher(zerolog.Nop(), n)
	o := &fakeObserver{}
	p.Register(o)

	for range n {
		p.Publish(testEvent("https://a.kz"))
	}
	p.Close()

	assert.Len(t, o.snapshot(), n)
}

func TestPublisher_PublishAfterCloseIsDropped(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	o := &fakeObserver{}
	p.Register(o)
	p.Close()

	assert.NotPanics(t, func() { p.Publish(testEvent("https://a.kz")) })
	assert.Empty(t, o.snapshot())
}

func TestPublisher_CloseIsIdempotent(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	p.Close()
	assert.NotPanics(t, p.Close)
}

func TestPublisher_FullQueueDoesNotBlock(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	o := &fakeObserver{started: make(chan struct{}, 3), release: make(chan struct{})}
	p.Register(o)

	p.Publish(testEvent("https://first.kz"))
	select {
	case <-o.started:
	case <-time.After(time.Second):
		t.Fatal("worker did not pick up the first event")
	}

	published := make(chan struct{})
	go func() {
		p.Publish(testEvent("https://second.kz"))
		p.Publish(testEvent("https://third.kz"))
		close(published)
	}()
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("Publish blocked on a full queue")
	}

	close(o.release)
	p.Close()

	got := o.snapshot()
	require.Len(t, got, 2)
	assert.Equal(t, "https://first.kz", got[0].URL)
	assert.Equal(t, "https://second.kz", got[1].URL)
}

func TestPublisher_ConcurrentPublishAndRegister(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1000)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			p.Register(&fakeObserver{})
		})
		wg.Go(func() {
			for range 10 {
				p.Publish(testEvent("https://a.kz"))
			}
		})
	}
	wg.Wait()
	p.Close()
}

func TestPublisher_ConcurrentPublishAndClose(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	p.Register(&fakeObserver{})
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			for range 100 {
				p.Publish(testEvent("https://a.kz"))
			}
		})
	}
	p.Close()
	wg.Wait()
}
