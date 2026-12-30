package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

const (
	notifyTimeout     = 5 * time.Second
	workerStopTimeout = time.Second
)

// Observer receives audit events from a Publisher.
type Observer interface {
	// Notify handles a single event. The Publisher logs a returned error and
	// does not retry.
	Notify(ctx context.Context, e Event) error
}

// Publisher delivers audit events to observers in the background. Every observer
// has its own queue and goroutine, so a slow observer does not delay the others.
// It is safe for concurrent use.
type Publisher struct {
	log        zerolog.Logger
	bufferSize int
	ctx        context.Context
	cancel     context.CancelFunc
	mu         sync.RWMutex
	workers    []*worker
	closed     bool
}

type worker struct {
	observer Observer
	events   chan Event
	done     chan struct{}
}

// NewPublisher returns a Publisher that queues up to bufferSize events for each
// observer. The caller must call Close to stop it.
func NewPublisher(log zerolog.Logger, bufferSize int) *Publisher {
	ctx, cancel := context.WithCancel(context.Background())
	return &Publisher{
		log:        log,
		bufferSize: bufferSize,
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Register adds an observer that receives all events published from now on.
// If the Publisher is closed, the observer is ignored and a warning is logged.
func (p *Publisher) Register(o Observer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		p.log.Warn().Msgf("audit publisher closed, observer %T ignored", o)
		return
	}
	w := &worker{
		observer: o,
		events:   make(chan Event, p.bufferSize),
		done:     make(chan struct{}),
	}
	p.workers = append(p.workers, w)
	go p.run(w)
}

// Publish queues e for every observer without blocking. If the queue of an
// observer is full, the event is dropped for that observer only. If the Publisher
// is closed, the event is dropped. A warning is logged in both cases.
func (p *Publisher) Publish(e Event) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		p.log.Warn().Str("action", string(e.Action)).Msg("audit publisher closed, event dropped")
		return
	}
	for _, w := range p.workers {
		select {
		case w.events <- e:
		default:
			p.log.Warn().Str("action", string(e.Action)).Msgf("audit queue of %T is full, event dropped", w.observer)
		}
	}
}

// Close stops accepting events and waits until the queued ones are delivered or
// ctx is done. In the latter case it cancels the deliveries in progress, drops the
// remaining events, waits for the workers to stop and returns the ctx error.
//
// After Close returns, observers are no longer used and may be closed. The only
// exception is an observer that does not return within workerStopTimeout after its
// context is cancelled: Close then returns an error that says so. Close may be
// called more than once.
func (p *Publisher) Close(ctx context.Context) error {
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		for _, w := range p.workers {
			close(w.events)
		}
	}
	workers := p.workers
	p.mu.Unlock()

	defer p.cancel()
	err := waitWorkers(ctx, workers)
	if err == nil {
		return nil
	}
	p.cancel()
	err = fmt.Errorf("deliver queued audit events: %w", err)

	stopCtx, cancel := context.WithTimeout(context.Background(), workerStopTimeout)
	defer cancel()
	if stopErr := waitWorkers(stopCtx, workers); stopErr != nil {
		return errors.Join(err, fmt.Errorf("stop audit workers: %w", stopErr))
	}
	return err
}

func waitWorkers(ctx context.Context, workers []*worker) error {
	for _, w := range workers {
		select {
		case <-w.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (p *Publisher) run(w *worker) {
	defer close(w.done)
	for e := range w.events {
		if p.ctx.Err() != nil {
			p.log.Warn().Int("events", len(w.events)+1).Msgf("audit publisher stopped, events for %T dropped", w.observer)
			return
		}
		p.notify(w.observer, e)
	}
}

func (p *Publisher) notify(o Observer, e Event) {
	ctx, cancel := context.WithTimeout(p.ctx, notifyTimeout)
	defer cancel()
	if err := o.Notify(ctx, e); err != nil {
		p.log.Error().Err(err).Str("action", string(e.Action)).Msgf("audit observer %T failed", o)
	}
}
