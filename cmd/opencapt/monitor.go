package main

import (
	"encoding/json"
	"net/http"
	"sort"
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
}

type monitorStatus struct {
	Version string
	Device  deviceStatus
	Active  int
	Jobs    []monitorJob
}

func (p *ippPrinter) serveStatus(w http.ResponseWriter, r *http.Request) {
	if r.Host != ippAddr && r.Host != "localhost:18631" {
		http.Error(w, "Local host required", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	device := deviceStatus{State: "unknown", Paper: -1}
	if p.probe != nil {
		device = p.probe()
	}
	snapshot := p.monitorStatus(device)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(snapshot)
}

func (p *ippPrinter) monitorStatus(device deviceStatus) monitorStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	result := monitorStatus{Version: appVersion, Device: device, Active: p.active, Jobs: make([]monitorJob, 0, len(p.jobs))}
	for _, job := range p.jobs {
		row := monitorJob{
			ID: job.id, Name: job.name, State: monitorJobState(job),
			Total: job.total, Printed: job.done, WaitReason: job.waitReason, ErrorDetail: job.errorDetail,
		}
		if job.id == p.active && job.state == jobProcessing && device.documentActive {
			row.Printed = min(row.Total, max(row.Printed, device.confirmed))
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
	// Active and waiting jobs first. Keep recent completed jobs below them.
	sort.Slice(result.Jobs, func(i, j int) bool {
		a, b := result.Jobs[i], result.Jobs[j]
		if a.ID == b.ID {
			return false
		}
		if a.ID == result.Active || b.ID == result.Active {
			return a.ID == result.Active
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
