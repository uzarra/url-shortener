package audit

import (
	"context"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

const notifyTimeout = 5 * time.Second

// Observer receives audit events from a Publisher.
type Observer interface {
	// Notify handles a single event. The Publisher logs a returned error and
	// does not retry.
	Notify(ctx context.Context, e Event) error
}

// Publisher queues audit events and delivers them to observers in a background
// goroutine. It is safe for concurrent use.
type Publisher struct {
	log       zerolog.Logger
	events    chan Event
	done      chan struct{}
	mu        sync.RWMutex
	observers []Observer
	closed    bool
}

// NewPublisher starts a Publisher whose queue holds up to bufferSize events.
// The caller must call Close to stop it.
func NewPublisher(log zerolog.Logger, bufferSize int) *Publisher {
	p := &Publisher{
		log:    log,
		events: make(chan Event, bufferSize),
		done:   make(chan struct{}),
	}
	go p.run()
	return p
}

// Register adds an observer that receives all events delivered from now on.
func (p *Publisher) Register(o Observer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.observers = append(p.observers, o)
}

// Publish queues e without blocking. If the queue is full or the Publisher is
// closed, the event is dropped and a warning is logged.
func (p *Publisher) Publish(e Event) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		p.log.Warn().Str("action", string(e.Action)).Msg("audit publisher closed, event dropped")
		return
	}
	select {
	case p.events <- e:
	default:
		p.log.Warn().Str("action", string(e.Action)).Msg("audit queue is full, event dropped")
	}
}

// Close stops accepting events and waits until the queued ones are delivered.
// It may be called more than once.
func (p *Publisher) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		<-p.done
		return
	}
	p.closed = true
	close(p.events)
	p.mu.Unlock()
	<-p.done
}

func (p *Publisher) run() {
	defer close(p.done)
	for e := range p.events {
		p.notifyAll(e)
	}
}

func (p *Publisher) notifyAll(e Event) {
	p.mu.RLock()
	observers := make([]Observer, len(p.observers))
	copy(observers, p.observers)
	p.mu.RUnlock()

	for _, o := range observers {
		ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
		if err := o.Notify(ctx, e); err != nil {
			p.log.Error().Err(err).Str("action", string(e.Action)).Msgf("audit observer %T failed", o)
		}
		cancel()
	}
}
