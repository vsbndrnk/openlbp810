package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMonitorShowsJamAndLivePageProgress(t *testing.T) {
	p := &ippPrinter{
		active: 4,
		jobs: map[int]*ippJob{
			3: {id: 3, state: jobCompleted, total: 3, done: 3},
			4: {id: 4, name: "Чертёж.pdf", state: jobProcessing, total: 8, done: 2},
			5: {id: 5, state: jobPending, total: 2},
		},
		probe: func() deviceStatus {
			return deviceStatus{State: "jam", Paper: 1, documentActive: true, confirmed: 3}
		},
	}
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://"+ippAddr+statusPath, nil))
	var snapshot monitorStatus
	if err := json.NewDecoder(rec.Body).Decode(&snapshot); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || snapshot.Device.State != "jam" || len(snapshot.Jobs) != 3 {
		t.Fatalf("unexpected status: %+v", snapshot)
	}
	job := snapshot.Jobs[0]
	if job.ID != 4 || job.Name != "Чертёж.pdf" || job.Printed != 3 || job.CurrentPage != 4 || job.Remaining != 5 || job.WaitReason != "media-jam" {
		t.Fatalf("unexpected active job: %+v", job)
	}
	if snapshot.Jobs[1].ID != 5 || snapshot.Jobs[2].ID != 3 {
		t.Fatalf("unexpected job order: %+v", snapshot.Jobs)
	}

	rec = httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.test"+statusPath, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status endpoint accepted a non-local host: %d", rec.Code)
	}
}
