package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/uzarra/url-shortener/internal/model"
)

// Errors returned by Deleter.
var (
	// ErrDeleterClosed means that the Deleter no longer accepts requests.
	ErrDeleterClosed = errors.New("deleter closed")
)

const (
	flushTimeout = 5 * time.Second
)

// URLDeleter marks URLs as deleted in a storage.
type URLDeleter interface {
	// DeleteURLs deletes the URLs that belong to the users who requested it and
	// ignores the rest.
	DeleteURLs(ctx context.Context, reqs []model.DeleteRequest) error
}

// Deleter deletes URLs in the background, merging requests of different users into
// batches. It is safe for concurrent use.
type Deleter struct {
	repo          URLDeleter
	log           zerolog.Logger
	batchSize     int
	flushInterval time.Duration
	merged        chan model.DeleteRequest
	mu            sync.RWMutex
	closed        bool
	producers     sync.WaitGroup
	done          chan struct{}
	sem           chan struct{}
}

// NewDeleter starts a Deleter. A batch is flushed to repo when it reaches
// batchSize or every flushInterval; maxWorkers limits the number of requests
// queued concurrently. The caller must call Close to stop it.
func NewDeleter(repo URLDeleter, log zerolog.Logger, batchSize int, flushInterval time.Duration, maxWorkers int) *Deleter {
	deleter := &Deleter{
		repo:          repo,
		log:           log,
		batchSize:     batchSize,
		flushInterval: flushInterval,
		merged:        make(chan model.DeleteRequest, batchSize),
		done:          make(chan struct{}),
		sem:           make(chan struct{}, maxWorkers),
	}
	go deleter.run()
	return deleter
}

func (d *Deleter) run() {
	defer close(d.done)
	ticker := time.NewTicker(d.flushInterval)
	defer ticker.Stop()
	buf := make([]model.DeleteRequest, 0, d.batchSize)

	for {
		select {
		case req, ok := <-d.merged:
			if !ok {
				d.flush(buf)
				return
			}
			buf = append(buf, req)
			if len(buf) >= d.batchSize {
				d.flush(buf)
				buf = make([]model.DeleteRequest, 0, d.batchSize)
			}
		case <-ticker.C:
			if len(buf) > 0 {
				d.flush(buf)
				buf = make([]model.DeleteRequest, 0, d.batchSize)
			}
		}
	}
}

// Delete schedules deletion of the user's URLs with the given short IDs and does
// not wait for it to finish; storage errors are only logged. It blocks while all
// workers are busy and returns the context error if ctx is done first. After Close
// it returns ErrDeleterClosed.
func (d *Deleter) Delete(ctx context.Context, userID string, ids []string) error {
	if userID == "" || len(ids) == 0 {
		return nil
	}

	select {
	case d.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}

	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		<-d.sem
		return ErrDeleterClosed
	}
	d.producers.Add(1)
	d.mu.RUnlock()

	go func() {
		defer d.producers.Done()
		defer func() { <-d.sem }()
		for _, id := range ids {
			d.merged <- model.DeleteRequest{UserID: userID, ShortID: id}
		}
	}()
	return nil
}

func (d *Deleter) flush(buf []model.DeleteRequest) {
	if len(buf) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	if err := d.repo.DeleteURLs(ctx, buf); err != nil {
		d.log.Error().Err(err).Int("count", len(buf)).Msg("failed to delete urls batch")
	}
}

// Close stops accepting requests and waits until the accepted ones are flushed.
// It may be called more than once.
func (d *Deleter) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		<-d.done
		return
	}
	d.closed = true
	d.mu.Unlock()
	d.producers.Wait()
	close(d.merged)
	<-d.done
}
