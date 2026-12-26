package main

import (
	"errors"
	"log"
	"slices"
	"sync"
	"time"
)

const (
	jobPending    = 3
	jobHeld       = 4
	jobProcessing = 5
	jobPaused     = 6
	jobCanceled   = 7
	jobAborted    = 8
	jobCompleted  = 9
	maxQueuedJobs = 4
)

type ippJob struct {
	id          int
	name, user  string
	state       int
	done, total int
	pageOffset  int
	created     time.Time
	cancel      chan struct{}
	waitReason  string
	errorDetail string
}

type queuedDocument struct {
	job   *ippJob
	pages []pbmPage
}

type printerWait struct {
	reason string
	detail string
}

func (err *printerWait) Error() string { return err.detail }

type ippPrinter struct {
	mu             sync.Mutex
	jobs           map[int]*ippJob
	nextID, active int
	receiving      int
	pending        []queuedDocument
	send           func([]pbmPage, func() bool, func(int)) error
	start          time.Time
	stopping       bool
	paused         bool
	pauseSignal    chan struct{}
	retryDelay     time.Duration
	probe          func() deviceStatus
}

func (job *ippJob) isCanceled() bool {
	select {
	case <-job.cancel:
		return true
	default:
		return false
	}
}

// Call these methods with p.mu held.
func (p *ippPrinter) queuedCount() int {
	count := len(p.pending)
	if p.active != 0 {
		count++
	}
	if p.receiving != 0 {
		count++
	}
	return count
}

func (p *ippPrinter) dispatch() {
	if p.stopping || p.paused || p.active != 0 || len(p.pending) == 0 {
		return
	}
	next := p.pending[0]
	p.pending = slices.Delete(p.pending, 0, 1)
	p.active = next.job.id
	p.pauseSignal = make(chan struct{})
	go p.printJob(next.job, next.pages, next.job.done, p.pauseSignal)
}

func (p *ippPrinter) canRemove(job *ippJob) bool {
	return job.state != jobProcessing && job.state < jobCanceled && !job.isCanceled()
}

func (p *ippPrinter) removeJob(job *ippJob) {
	close(job.cancel)
	if p.active != job.id && p.receiving != job.id {
		job.state = jobCanceled
		p.pending = slices.DeleteFunc(p.pending, func(doc queuedDocument) bool { return doc.job == job })
	}
}

func (p *ippPrinter) printJob(job *ippJob, pages []pbmPage, offset int, pause <-chan struct{}) {
	stop := func() bool {
		select {
		case <-pause:
			return true
		default:
			return job.isCanceled()
		}
	}
	progress := func(confirmed int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		job.done = max(job.done, offset+confirmed)
		job.waitReason = ""
	}
	var err error
	for {
		p.mu.Lock()
		if stop() || p.stopping {
			p.mu.Unlock()
			err = errPrintCanceled
			break
		}
		job.state = jobProcessing
		job.pageOffset = offset
		p.mu.Unlock()

		err = p.send(pages[offset:], stop, progress)
		var wait *printerWait
		if !errors.As(err, &wait) {
			break
		}
		p.mu.Lock()
		if job.waitReason != wait.reason {
			log.Printf("Job %d waiting for printer: %s", job.id, wait)
		}
		job.state, job.waitReason = jobPending, wait.reason
		p.mu.Unlock()
		select {
		case <-job.cancel:
		case <-pause:
		case <-time.After(p.retryDelay):
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() {
		job.waitReason = ""
		p.active = 0
		p.dispatch()
	}()
	if errors.Is(err, errPrintCanceled) {
		if p.paused && !p.stopping && !job.isCanceled() {
			job.state = jobPaused
			p.pending = slices.Insert(p.pending, 0, queuedDocument{job, pages})
			return
		}
		job.state = jobCanceled
		return
	}
	if err != nil {
		log.Printf("Job %d stopped after %d confirmed pages: %v", job.id, job.done, err)
		job.state = jobAborted
		job.errorDetail = err.Error()
		return
	}
	job.state = jobCompleted
	log.Printf("Job %d completed: %d pages", job.id, job.done)
}
