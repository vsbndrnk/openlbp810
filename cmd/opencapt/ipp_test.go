package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	ipp "github.com/OpenPrinting/goipp"
)

func TestIPPWaitsAndResumesFIFO(t *testing.T) {
	firstWait := make(chan struct{}, 1)
	ready := make(chan struct{})
	completed := make(chan byte, 2)
	p := &ippPrinter{
		jobs: make(map[int]*ippJob), start: time.Now(), retryDelay: 10 * time.Millisecond,
		send: func(pages []pbmPage, _ func() bool, progress func(int)) error {
			select {
			case <-ready:
				completed <- pages[0].raster[0]
				progress(1)
				return nil
			default:
				select {
				case firstWait <- struct{}{}:
				default:
				}
				return &printerWait{reason: "media-empty", detail: "Out of paper"}
			}
		},
	}
	p.mu.Lock()
	for id := 1; id <= 3; id++ {
		job := &ippJob{id: id, state: jobPending, total: 1, cancel: make(chan struct{})}
		p.jobs[id] = job
		p.pending = append(p.pending, queuedDocument{job, []pbmPage{{raster: []byte{byte(id)}}}})
	}
	p.dispatch()
	p.mu.Unlock()
	select {
	case <-firstWait:
	case <-time.After(time.Second):
		t.Fatal("job never reached printer")
	}
	deadline := time.After(time.Second)
	for {
		p.mu.Lock()
		waiting := p.jobs[1].state == jobPending && p.jobs[1].waitReason == "media-empty"
		count := p.queuedCount()
		p.mu.Unlock()
		if waiting && count == 3 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("job did not remain queued while printer was unavailable")
		case <-time.After(time.Millisecond):
		}
	}
	cancel := ipp.NewRequest(ipp.DefaultVersion, ipp.OpCancelJob, 9)
	cancel.Operation = ipp.Attributes{intAttr("job-id", ipp.TagInteger, 2)}
	if got := p.handleIPP(cancel, ipp.NewResponse(ipp.DefaultVersion, ipp.StatusOk, 9), nil); got != ipp.StatusOk {
		t.Fatalf("cancel returned %s", got)
	}
	close(ready)
	var order []byte
	for range 2 {
		select {
		case id := <-completed:
			order = append(order, id)
		case <-time.After(time.Second):
			t.Fatalf("printing did not resume: %v", order)
		}
	}
	if !reflect.DeepEqual(order, []byte{1, 3}) {
		t.Fatalf("expected FIFO with the canceled job skipped, got %v", order)
	}
}

func TestIPPPrintJob(t *testing.T) {
	printed := make(chan pbmPage, 2)
	p := &ippPrinter{
		jobs: make(map[int]*ippJob), start: time.Now(),
		send: func(pages []pbmPage, _ func() bool, progress func(int)) error {
			if len(pages) != 2 {
				t.Errorf("expected one document with two pages, got %d", len(pages))
			}
			for i, page := range pages {
				printed <- page
				progress(i + 1)
			}
			return nil
		},
	}
	raster := append([]byte("RaS2"), make([]byte, 1796)...)
	for offset, value := range map[int]uint32{
		276: 600, 280: 600, 372: 8, 376: 1, 384: 1, 388: 1, 392: 1, 400: 3,
	} {
		binary.BigEndian.PutUint32(raster[offset+4:], value)
	}
	raster = append(raster, 0, 0, 0x80) // One row containing one black pixel.
	raster = append(raster, raster[4:]...)
	request := ipp.NewRequest(ipp.DefaultVersion, ipp.OpPrintJob, 7)
	request.Operation = ipp.Attributes{
		textAttr("attributes-charset", ipp.TagCharset, "utf-8"),
		textAttr("attributes-natural-language", ipp.TagLanguage, "en"),
		textAttr("printer-uri", ipp.TagURI, printerURI),
		textAttr("document-format", ipp.TagMimeType, documentFormat),
	}
	data, err := request.EncodeBytes()
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, ippPath, bytes.NewReader(append(data, raster...)))
	req.Header.Set("Content-Type", "application/ipp")
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	var response ipp.Message
	if err := response.Decode(rec.Body); err != nil {
		t.Fatal(err)
	}
	if response.Code != ipp.Code(ipp.StatusOk) || response.RequestID != 7 {
		t.Fatalf("IPP response code %v, request %d", ipp.Status(response.Code), response.RequestID)
	}
	for range 2 {
		select {
		case page := <-printed:
			x, y := (rasterWidth-8)/2, (rasterHeight-1)/2
			if got := page.raster[y*rasterWidth/8+x/8]; got != 0x08 {
				t.Fatalf("black pixel was not centered: got 0x%02x", got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("job was not sent to the print worker")
		}
	}
}
