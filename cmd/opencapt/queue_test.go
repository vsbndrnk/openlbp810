package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestPauseQueueAtPageBoundary(t *testing.T) {
	for _, removePaused := range []bool{false, true} {
		name := "resume remaining pages"
		if removePaused {
			name = "remove paused job and print next"
		}
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			releaseFirstPage := make(chan struct{})
			printed := make(chan byte, 8)
			p := &ippPrinter{
				jobs: make(map[int]*ippJob),
				send: func(pages []pbmPage, stop func() bool, progress func(int)) error {
					for i, page := range pages {
						if stop() {
							return errPrintCanceled
						}
						marker := page.raster[0]
						if marker == 1 {
							close(started)
							<-releaseFirstPage
						}
						printed <- marker
						progress(i + 1)
					}
					return nil
				},
			}
			p.mu.Lock()
			for i, markers := range [][]byte{{1, 2, 3}, {4}, {5}} {
				job := &ippJob{id: i + 1, state: jobPending, total: len(markers), cancel: make(chan struct{})}
				p.jobs[job.id] = job
				document := queuedDocument{job: job}
				for _, marker := range markers {
					document.pages = append(document.pages, pbmPage{raster: []byte{marker}})
				}
				p.pending = append(p.pending, document)
			}
			p.dispatch()
			p.mu.Unlock()
			defer func() {
				select {
				case <-releaseFirstPage:
				default:
					close(releaseFirstPage)
				}
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("first page did not start")
			}
			queueRequest(t, p, "/queue/remove?id=1", http.StatusConflict)
			queueRequest(t, p, "/queue/remove?id=2", http.StatusNoContent)
			queueRequest(t, p, "/queue/pause", http.StatusNoContent)
			if status := p.monitorStatus(deviceStatus{}, nil); status.QueueState != "pausing" || status.Jobs[0].CanRemove {
				t.Fatalf("unsafe pause transition: %+v", status)
			}
			queueRequest(t, p, "/queue/remove?id=1", http.StatusConflict)
			queueRequest(t, p, "/queue/resume", http.StatusConflict)
			close(releaseFirstPage)
			deadline := time.Now().Add(time.Second)
			for {
				status := p.monitorStatus(deviceStatus{}, nil)
				if status.QueueState == "paused" {
					if status.Active != 0 || len(status.Jobs) != 2 || status.Jobs[0].ID != 1 ||
						status.Jobs[0].State != "paused" || status.Jobs[0].Printed != 1 || !status.Jobs[0].CanRemove {
						t.Fatalf("unexpected paused queue: %+v", status)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("queue did not pause")
				}
				time.Sleep(time.Millisecond)
			}
			want := []byte{1, 2, 3, 5}
			if removePaused {
				queueRequest(t, p, "/queue/remove?id=1", http.StatusNoContent)
				queueRequest(t, p, "/queue/remove?id=1", http.StatusNoContent)
				want = []byte{1, 5}
			}
			if len(printed) != 1 {
				t.Fatal("a page started printing while the queue was paused")
			}
			queueRequest(t, p, "/queue/resume", http.StatusNoContent)
			var got []byte
			for range want {
				select {
				case page := <-printed:
					got = append(got, page)
				case <-time.After(time.Second):
					t.Fatalf("printing did not finish: %v", got)
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("printed %v, want %v", got, want)
			}
		})
	}
}

func queueRequest(t *testing.T, p *ippPrinter, path string, want int) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "http://"+ippAddr+path, nil)
	request.Header.Set("X-OpenLBP-Control", "1")
	response := httptest.NewRecorder()
	p.ServeHTTP(response, request)
	if response.Code != want {
		t.Fatalf("%s returned %d, want %d", path, response.Code, want)
	}
}
