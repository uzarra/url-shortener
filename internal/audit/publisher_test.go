package audit

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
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

func closePublisher(t *testing.T, p *Publisher) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, p.Close(ctx))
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
	closePublisher(t, p)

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
	closePublisher(t, p)

	assert.Equal(t, []Event{e}, failing.snapshot())
	assert.Equal(t, []Event{e}, healthy.snapshot())
}

func TestPublisher_NotifyContextHasDeadline(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	o := &fakeObserver{}
	p.Register(o)

	p.Publish(testEvent("https://a.kz"))
	closePublisher(t, p)

	o.mu.Lock()
	defer o.mu.Unlock()
	assert.True(t, o.hadDeadline, "observer must be notified with a bounded context")
}

func TestPublisher_WithoutObservers(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	p.Publish(testEvent("https://a.kz"))
	closePublisher(t, p)
}

func TestPublisher_CloseDrainsQueue(t *testing.T) {
	const n = 50
	p := NewPublisher(zerolog.Nop(), n)
	o := &fakeObserver{}
	p.Register(o)

	for range n {
		p.Publish(testEvent("https://a.kz"))
	}
	closePublisher(t, p)

	assert.Len(t, o.snapshot(), n)
}

func TestPublisher_PublishAfterCloseIsDropped(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	o := &fakeObserver{}
	p.Register(o)
	closePublisher(t, p)

	assert.NotPanics(t, func() { p.Publish(testEvent("https://a.kz")) })
	assert.Empty(t, o.snapshot())
}

func TestPublisher_CloseIsIdempotent(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	closePublisher(t, p)
	assert.NotPanics(t, func() { closePublisher(t, p) })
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
	closePublisher(t, p)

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
	closePublisher(t, p)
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
	closePublisher(t, p)
	wg.Wait()
}

func TestPublisher_SlowObserverDoesNotBlockOthers(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	slow := &fakeObserver{release: make(chan struct{})}
	healthy := &fakeObserver{}
	p.Register(slow)
	p.Register(healthy)

	events := []Event{testEvent("https://a.kz"), testEvent("https://b.kz")}
	for _, e := range events {
		p.Publish(e)
	}
	assert.Eventually(t, func() bool { return len(healthy.snapshot()) == len(events) }, time.Second, time.Millisecond)
	assert.Empty(t, slow.snapshot())

	close(slow.release)
	closePublisher(t, p)
	assert.Equal(t, events, slow.snapshot())
}

func TestPublisher_CloseStopsWaitingWhenContextIsDone(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	stuck := &fakeObserver{started: make(chan struct{}, 2), release: make(chan struct{})}
	p.Register(stuck)
	p.Publish(testEvent("https://a.kz"))
	p.Publish(testEvent("https://b.kz"))
	<-stuck.started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := p.Close(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "stop audit workers")

	close(stuck.release)
	closePublisher(t, p)
	assert.Len(t, stuck.snapshot(), 1, "events queued after the deadline must be dropped")
}

func TestPublisher_RegisterAfterCloseIsIgnored(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 1)
	closePublisher(t, p)
	o := &fakeObserver{}
	assert.NotPanics(t, func() { p.Register(o) })
	assert.Empty(t, o.snapshot())
}

type cancelAwareObserver struct {
	started  chan struct{}
	finished atomic.Bool
}

func (o *cancelAwareObserver) Notify(ctx context.Context, _ Event) error {
	close(o.started)
	<-ctx.Done()
	time.Sleep(50 * time.Millisecond)
	o.finished.Store(true)
	return ctx.Err()
}

func TestPublisher_CloseWaitsForWorkersAfterCancel(t *testing.T) {
	p := NewPublisher(zerolog.Nop(), 10)
	o := &cancelAwareObserver{started: make(chan struct{})}
	p.Register(o)
	p.Publish(testEvent("https://a.kz"))
	p.Publish(testEvent("https://b.kz"))
	<-o.started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := p.Close(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotContains(t, err.Error(), "stop audit workers")
	assert.True(t, o.finished.Load(), "Close must not return while an observer is in use")
}
