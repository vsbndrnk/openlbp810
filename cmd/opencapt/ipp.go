package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"sort"
	"time"

	ipp "github.com/OpenPrinting/goipp"
)

const (
	ippAddr        = "127.0.0.1:18631"
	ippPath        = "/ipp/print"
	printerURI     = "ipp://" + ippAddr + ippPath
	appName        = "OpenLBP 810"
	printerName    = "Canon LBP-810 (" + appName + ")"
	documentFormat = "image/pwg-raster"
	mediaA4        = "iso_a4_210x297mm"
)

func newIPPServer(send func([]pbmPage, func() bool, func(int)) error) (*http.Server, *ippPrinter) {
	p := &ippPrinter{jobs: make(map[int]*ippJob), send: send, start: time.Now(), retryDelay: 2 * time.Second, probe: readDeviceStatus}
	return &http.Server{
		Addr: ippAddr, Handler: p, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 120 * time.Second, WriteTimeout: 125 * time.Second, IdleTimeout: 15 * time.Second,
		MaxHeaderBytes: 16 << 10,
	}, p
}

func serveIPP(send func([]pbmPage, func() bool, func(int)) error) error {
	server, _ := newIPPServer(send)
	log.Printf("IPP ready at http://%s%s", ippAddr, ippPath)
	return server.ListenAndServe()
}

func (p *ippPrinter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == statusPath {
		p.serveStatus(w, r)
		return
	}
	if p.serveQueueControl(w, r) {
		return
	}
	if r.URL.Path != ippPath {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/ipp" {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	body := bufio.NewReader(http.MaxBytesReader(w, r.Body, 128<<20))
	var request ipp.Message
	if err := request.Decode(io.LimitReader(body, 64<<10)); err != nil {
		http.Error(w, "Invalid IPP request", http.StatusBadRequest)
		return
	}
	response := ipp.NewResponse(request.Version, ipp.StatusOk, request.RequestID)
	response.Operation = ipp.Attributes{
		textAttr("attributes-charset", ipp.TagCharset, "utf-8"),
		textAttr("attributes-natural-language", ipp.TagLanguage, "en"),
	}
	if request.Version != ipp.MakeVersion(1, 0) && request.Version != ipp.MakeVersion(1, 1) && request.Version != ipp.MakeVersion(2, 0) {
		response.Version = ipp.MakeVersion(2, 0)
		response.Code = ipp.Code(ipp.StatusErrorVersionNotSupported)
	} else {
		response.Code = ipp.Code(p.handleIPP(&request, response, body))
	}
	if response.Groups != nil {
		response.Groups = append(ipp.Groups{{Tag: ipp.TagOperationGroup, Attrs: response.Operation}}, response.Groups...)
	}
	op := ipp.Op(request.Code)
	if response.Code != ipp.Code(ipp.StatusOk) || (op != ipp.OpGetJobAttributes && op != ipp.OpGetPrinterAttributes && op != ipp.OpGetJobs) {
		log.Printf("IPP %s -> %s", op, ipp.Status(response.Code))
	}
	w.Header().Set("Content-Type", "application/ipp")
	if err := response.Encode(w); err != nil {
		log.Printf("Encode IPP response: %v", err)
	}
}

func (p *ippPrinter) handleIPP(req, res *ipp.Message, body *bufio.Reader) ipp.Status {
	op := ipp.Op(req.Code)
	if op == ipp.OpPrintJob || op == ipp.OpSendDocument || op == ipp.OpValidateJob || op == ipp.OpCreateJob {
		if format := strAttr(req.Operation, "document-format", documentFormat); format != documentFormat && format != "application/octet-stream" {
			return ipp.StatusErrorDocumentFormatNotSupported
		}
		if strAttr(req.Operation, "compression", "none") != "none" {
			return ipp.StatusErrorCompressionNotSupported
		}
		if v := attr(req.Job, "copies"); v != nil && v != ipp.Integer(1) {
			return ipp.StatusErrorAttributesOrValues
		}
	}
	id, _ := attr(req.Operation, "job-id").(ipp.Integer)
	if id == 0 {
		fmt.Sscanf(strAttr(req.Operation, "job-uri", ""), printerURI+"/%d", &id)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	job := p.jobs[int(id)]
	switch op {
	case ipp.OpGetPrinterAttributes:
		res.Printer = p.printerAttributes()
	case ipp.OpValidateJob:
	case ipp.OpGetJobs:
		res.Groups = ipp.Groups{}
		which := strAttr(req.Operation, "which-jobs", "not-completed")
		ids := make([]int, 0, len(p.jobs))
		for id := range p.jobs {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			j := p.jobs[id]
			finished := j.state >= jobCanceled
			if which == "all" || (which == "completed") == finished {
				res.Groups = append(res.Groups, ipp.Group{Tag: ipp.TagJobGroup, Attrs: p.jobAttributes(j)})
			}
		}
	case ipp.OpGetJobAttributes:
		if job == nil {
			return ipp.StatusErrorNotFound
		}
		res.Job = p.jobAttributes(job)
	case ipp.OpCancelJob:
		if job == nil {
			return ipp.StatusErrorNotFound
		}
		if !p.canRemove(job) {
			return ipp.StatusErrorNotPossible
		}
		p.removeJob(job)
	case ipp.OpPrintJob, ipp.OpCreateJob, ipp.OpSendDocument:
		if p.stopping {
			return ipp.StatusErrorNotAcceptingJobs
		}
		if op != ipp.OpCreateJob && (p.receiving != 0 || p.queuedCount() >= maxQueuedJobs) {
			return ipp.StatusErrorBusy
		}
		if op == ipp.OpSendDocument {
			if job == nil {
				return ipp.StatusErrorNotFound
			}
			if job.state != jobHeld || attr(req.Operation, "last-document") != ipp.Boolean(true) {
				return ipp.StatusErrorNotPossible
			}
		} else {
			for key, existing := range p.jobs {
				if existing.state == jobHeld && time.Since(existing.created) > 2*time.Minute {
					existing.state = jobAborted
				}
				if existing.state >= jobCanceled && key <= p.nextID-32 {
					delete(p.jobs, key)
				}
			}
			if len(p.jobs) >= 64 {
				return ipp.StatusErrorBusy
			}
			p.nextID++
			job = &ippJob{
				id: p.nextID, state: jobHeld, created: time.Now(), cancel: make(chan struct{}),
				name: strAttr(req.Operation, "job-name", "Document"),
				user: strAttr(req.Operation, "requesting-user-name", "local"),
			}
			p.jobs[job.id] = job
		}
		if op == ipp.OpCreateJob {
			res.Job = p.jobAttributes(job)
			return ipp.StatusOk
		}
		p.receiving, job.state = job.id, jobPending
		p.mu.Unlock()
		pages, err := decodePWG(body)
		p.mu.Lock()
		p.receiving = 0
		if err != nil || job.isCanceled() || p.stopping {
			job.state = jobAborted
			if job.isCanceled() {
				job.state = jobCanceled
				return ipp.StatusErrorJobCanceled
			}
			if p.stopping {
				return ipp.StatusErrorNotAcceptingJobs
			}
			log.Printf("Job %d raster: %v", job.id, err)
			return ipp.StatusErrorDocumentFormatError
		}
		job.total = len(pages)
		p.pending = append(p.pending, queuedDocument{job: job, pages: pages})
		res.Job = p.jobAttributes(job)
		p.dispatch()
	default:
		return ipp.StatusErrorOperationNotSupported
	}
	return ipp.StatusOk
}
