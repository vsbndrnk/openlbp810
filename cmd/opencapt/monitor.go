package main

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
)

const statusPath = "/status"

type deviceStatus struct {
	State string
	Paper int

	documentActive bool
	confirmed      int
}

type monitorJob struct {
	ID          int
	Name        string
	State       string
	Total       int
	Printed     int
	Remaining   int
	CurrentPage int
	WaitReason  string
	ErrorDetail string
	CanRemove   bool
}

type monitorStatus struct {
	Version    string
	Device     deviceStatus
	Active     int
	Jobs       []monitorJob
	QueueState string
}

func localMonitorHost(host string) bool {
	return host == ippAddr || host == "localhost:18631"
}

func (p *ippPrinter) serveQueueControl(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/queue/pause", "/queue/resume", "/queue/remove":
	default:
		return false
	}
	if !localMonitorHost(r.Host) || r.Header.Get("X-OpenLBP-Control") != "1" {
		w.WriteHeader(http.StatusForbidden)
		return true
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return true
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopping {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	switch r.URL.Path {
	case "/queue/pause":
		if !p.paused {
			p.paused = true
			if p.active != 0 {
				close(p.pauseSignal)
			}
		}
	case "/queue/resume":
		if p.paused && p.active != 0 {
			w.WriteHeader(http.StatusConflict)
			return true
		}
		p.paused = false
		p.dispatch()
	case "/queue/remove":
		id, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil || id < 1 {
			w.WriteHeader(http.StatusBadRequest)
			return true
		}
		job := p.jobs[id]
		if job == nil {
			w.WriteHeader(http.StatusNotFound)
			return true
		}
		if !job.isCanceled() {
			if !p.canRemove(job) {
				w.WriteHeader(http.StatusConflict)
				return true
			}
			p.removeJob(job)
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return true
}

func (p *ippPrinter) serveStatus(w http.ResponseWriter, r *http.Request) {
	if !localMonitorHost(r.Host) {
		http.Error(w, "Local host required", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	p.mu.Lock()
	activeRun := p.pauseSignal
	p.mu.Unlock()
	device := deviceStatus{State: "unknown", Paper: -1}
	if p.probe != nil {
		device = p.probe()
	}
	snapshot := p.monitorStatus(device, activeRun)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (p *ippPrinter) monitorStatus(device deviceStatus, activeRun chan struct{}) monitorStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	queueState := "running"
	if p.paused {
		queueState = "paused"
		if p.active != 0 {
			queueState = "pausing"
		}
	}
	result := monitorStatus{Version: appVersion, Device: device, Active: p.active, QueueState: queueState, Jobs: make([]monitorJob, 0, len(p.jobs))}
	for _, job := range p.jobs {
		if job.isCanceled() {
			continue
		}
		row := monitorJob{
			ID: job.id, Name: job.name, State: monitorJobState(job),
			Total: job.total, Printed: job.done, WaitReason: job.waitReason, ErrorDetail: job.errorDetail, CanRemove: p.canRemove(job),
		}
		if job.id == p.active && job.state == jobProcessing && device.documentActive && activeRun == p.pauseSignal {
			row.Printed = min(row.Total, max(row.Printed, job.pageOffset+device.confirmed))
			if row.Printed < row.Total && (device.State == "printing" || device.State == "jam") {
				row.CurrentPage = row.Printed + 1
			}
			if device.State == "jam" {
				row.State, row.WaitReason = "waiting", "media-jam"
			}
		}
		row.Remaining = max(0, row.Total-row.Printed)
		result.Jobs = append(result.Jobs, row)
	}
	pendingOrder := make(map[int]int, len(p.pending))
	for i, doc := range p.pending {
		pendingOrder[doc.job.id] = i + 1
	}
	// Match dispatch order, followed by jobs still receiving data and recent history.
	sort.Slice(result.Jobs, func(i, j int) bool {
		a, b := result.Jobs[i], result.Jobs[j]
		if a.ID == b.ID {
			return false
		}
		if a.ID == result.Active || b.ID == result.Active {
			return a.ID == result.Active
		}
		aPosition, bPosition := pendingOrder[a.ID], pendingOrder[b.ID]
		if aPosition != bPosition {
			return bPosition == 0 || (aPosition != 0 && aPosition < bPosition)
		}
		aOpen := a.State == "queued" || a.State == "receiving" || a.State == "printing" || a.State == "waiting"
		bOpen := b.State == "queued" || b.State == "receiving" || b.State == "printing" || b.State == "waiting"
		if aOpen != bOpen {
			return aOpen
		}
		if aOpen {
			return a.ID < b.ID
		}
		return a.ID > b.ID
	})
	return result
}

func monitorJobState(job *ippJob) string {
	switch job.state {
	case jobPending:
		if job.waitReason != "" {
			return "waiting"
		}
		return "queued"
	case jobHeld:
		return "receiving"
	case jobProcessing:
		return "printing"
	case jobPaused:
		return "paused"
	case jobCanceled:
		return "canceled"
	case jobAborted:
		return "failed"
	case jobCompleted:
		return "completed"
	default:
		return "unknown"
	}
}
