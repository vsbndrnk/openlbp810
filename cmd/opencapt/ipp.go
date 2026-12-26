package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"slices"
	"sort"
	"sync"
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

	jobPending    = 3
	jobHeld       = 4
	jobProcessing = 5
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
	created     time.Time
	canceled    bool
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
	retryDelay     time.Duration
	probe          func() deviceStatus
}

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

func textAttr(name string, tag ipp.Tag, values ...string) ipp.Attribute {
	a := ipp.Attribute{Name: name}
	for _, v := range values {
		a.Values.Add(tag, ipp.String(v))
	}
	return a
}

func intAttr(name string, tag ipp.Tag, values ...int) ipp.Attribute {
	a := ipp.Attribute{Name: name}
	for _, v := range values {
		a.Values.Add(tag, ipp.Integer(v))
	}
	return a
}

func attr(attrs ipp.Attributes, name string) ipp.Value {
	for _, a := range attrs {
		if a.Name == name && len(a.Values) != 0 {
			return a.Values[0].V
		}
	}
	return nil
}

func strAttr(attrs ipp.Attributes, name, fallback string) string {
	if v, ok := attr(attrs, name).(ipp.String); ok && v != "" {
		return string(v)
	}
	return fallback
}

func (p *ippPrinter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == statusPath {
		p.serveStatus(w, r)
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
	limited := &limitedIPPHeader{reader: body, left: 64 << 10}
	if err := request.Decode(limited); err != nil {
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
		if job.state >= jobCanceled {
			return ipp.StatusErrorNotPossible
		}
		if !job.canceled {
			job.canceled = true
			close(job.cancel)
		}
		if p.active != job.id && p.receiving != job.id {
			job.state = jobCanceled
			p.pending = slices.DeleteFunc(p.pending, func(doc queuedDocument) bool { return doc.job == job })
		}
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
		if err != nil || job.canceled || p.stopping {
			job.state = jobAborted
			if job.canceled {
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
	if p.stopping || p.active != 0 || len(p.pending) == 0 {
		return
	}
	next := p.pending[0]
	p.pending = slices.Delete(p.pending, 0, 1)
	p.active = next.job.id
	go p.printJob(next.job, next.pages)
}

func (p *ippPrinter) printJob(job *ippJob, pages []pbmPage) {
	canceled := func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return job.canceled
	}
	progress := func(confirmed int) {
		p.mu.Lock()
		defer p.mu.Unlock()
		job.done = confirmed
		job.waitReason = ""
	}
	var err error
	for {
		p.mu.Lock()
		if job.canceled || p.stopping {
			p.mu.Unlock()
			err = errPrintCanceled
			break
		}
		job.state = jobProcessing
		p.mu.Unlock()

		err = p.send(pages, canceled, progress)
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

func (p *ippPrinter) jobAttributes(j *ippJob) ipp.Attributes {
	reason := "none"
	switch j.state {
	case jobHeld:
		reason = "job-data-insufficient"
	case jobPending:
		reason = "job-queued-for-marker"
		if j.waitReason != "" {
			reason = "printer-stopped"
		}
	case jobCanceled:
		reason = "job-canceled-by-user"
	case jobAborted:
		reason = "aborted-by-system"
	case jobCompleted:
		reason = "job-completed-successfully"
	}
	return ipp.Attributes{
		intAttr("job-id", ipp.TagInteger, j.id),
		textAttr("job-uri", ipp.TagURI, fmt.Sprintf("%s/%d", printerURI, j.id)),
		textAttr("job-printer-uri", ipp.TagURI, printerURI),
		textAttr("job-name", ipp.TagName, j.name),
		textAttr("job-originating-user-name", ipp.TagName, j.user),
		intAttr("job-state", ipp.TagEnum, j.state),
		textAttr("job-state-reasons", ipp.TagKeyword, reason),
		intAttr("job-impressions", ipp.TagInteger, j.total),
		intAttr("job-impressions-completed", ipp.TagInteger, j.done),
		intAttr("job-media-sheets-completed", ipp.TagInteger, j.done),
		intAttr("time-at-creation", ipp.TagInteger, int(j.created.Sub(p.start).Seconds())),
	}
}

func (p *ippPrinter) printerAttributes() ipp.Attributes {
	resolution := ipp.Resolution{Xres: 600, Yres: 600, Units: ipp.UnitsDpi}
	size := ipp.Collection{
		intAttr("x-dimension", ipp.TagInteger, 21000),
		intAttr("y-dimension", ipp.TagInteger, 29700),
	}
	media := ipp.Collection{
		ipp.MakeAttribute("media-size", ipp.TagBeginCollection, size),
		textAttr("media-size-name", ipp.TagKeyword, mediaA4),
		textAttr("media-source", ipp.TagKeyword, "main"),
		textAttr("media-type", ipp.TagKeyword, "stationery"),
		intAttr("media-top-margin", ipp.TagInteger, 500),
		intAttr("media-bottom-margin", ipp.TagInteger, 500),
		intAttr("media-left-margin", ipp.TagInteger, 500),
		intAttr("media-right-margin", ipp.TagInteger, 500),
	}
	state, reason := 3, "none"
	if p.active != 0 {
		state = 4
		if why := p.jobs[p.active].waitReason; why != "" {
			state, reason = 5, why
		}
	}
	return ipp.Attributes{
		textAttr("printer-uri-supported", ipp.TagURI, printerURI),
		textAttr("uri-authentication-supported", ipp.TagKeyword, "none"),
		textAttr("uri-security-supported", ipp.TagKeyword, "none"),
		textAttr("printer-name", ipp.TagName, printerName),
		textAttr("printer-info", ipp.TagText, printerName),
		textAttr("printer-make-and-model", ipp.TagText, "Canon LBP-810"),
		textAttr("printer-uuid", ipp.TagURI, "urn:uuid:904dd2e6-f510-4914-8bf5-cdd9dd640810"),
		textAttr("printer-device-id", ipp.TagText, "MFG:Canon;MDL:LBP-810;CMD:PWGRaster;CLS:PRINTER;"),
		intAttr("printer-state", ipp.TagEnum, state),
		textAttr("printer-state-reasons", ipp.TagKeyword, reason),
		ipp.MakeAttribute("printer-is-accepting-jobs", ipp.TagBoolean, ipp.Boolean(!p.stopping)),
		ipp.MakeAttribute("multiple-document-jobs-supported", ipp.TagBoolean, ipp.Boolean(false)),
		intAttr("queued-job-count", ipp.TagInteger, p.queuedCount()),
		intAttr("printer-up-time", ipp.TagInteger, int(time.Since(p.start).Seconds())+1),
		intAttr("pages-per-minute", ipp.TagInteger, 8),
		textAttr("charset-configured", ipp.TagCharset, "utf-8"),
		textAttr("charset-supported", ipp.TagCharset, "utf-8"),
		textAttr("natural-language-configured", ipp.TagLanguage, "en"),
		textAttr("generated-natural-language-supported", ipp.TagLanguage, "en"),
		textAttr("document-format-default", ipp.TagMimeType, documentFormat),
		textAttr("document-format-supported", ipp.TagMimeType, documentFormat, "application/octet-stream"),
		textAttr("compression-supported", ipp.TagKeyword, "none"),
		textAttr("ipp-versions-supported", ipp.TagKeyword, "1.1", "2.0"),
		intAttr("operations-supported", ipp.TagEnum,
			int(ipp.OpPrintJob), int(ipp.OpValidateJob), int(ipp.OpCreateJob), int(ipp.OpSendDocument),
			int(ipp.OpCancelJob), int(ipp.OpGetJobAttributes), int(ipp.OpGetJobs), int(ipp.OpGetPrinterAttributes)),
		textAttr("job-creation-attributes-supported", ipp.TagKeyword, "copies", "media", "media-col", "print-color-mode", "sides", "printer-resolution", "print-quality"),
		textAttr("media-default", ipp.TagKeyword, mediaA4),
		textAttr("media-supported", ipp.TagKeyword, mediaA4),
		textAttr("media-ready", ipp.TagKeyword, mediaA4),
		textAttr("media-source-supported", ipp.TagKeyword, "main"),
		textAttr("media-type-supported", ipp.TagKeyword, "stationery"),
		textAttr("media-col-supported", ipp.TagKeyword, "media-size", "media-size-name", "media-source", "media-type", "media-top-margin", "media-bottom-margin", "media-left-margin", "media-right-margin"),
		ipp.MakeAttribute("media-size-supported", ipp.TagBeginCollection, size),
		ipp.MakeAttribute("media-col-default", ipp.TagBeginCollection, media),
		ipp.MakeAttribute("media-col-database", ipp.TagBeginCollection, media),
		ipp.MakeAttribute("media-col-ready", ipp.TagBeginCollection, media),
		textAttr("sides-default", ipp.TagKeyword, "one-sided"),
		textAttr("sides-supported", ipp.TagKeyword, "one-sided"),
		textAttr("print-color-mode-default", ipp.TagKeyword, "monochrome"),
		textAttr("print-color-mode-supported", ipp.TagKeyword, "monochrome"),
		ipp.MakeAttribute("color-supported", ipp.TagBoolean, ipp.Boolean(false)),
		intAttr("copies-default", ipp.TagInteger, 1),
		ipp.MakeAttribute("copies-supported", ipp.TagRange, ipp.Range{Lower: 1, Upper: 1}),
		intAttr("print-quality-default", ipp.TagEnum, 4),
		intAttr("print-quality-supported", ipp.TagEnum, 4),
		ipp.MakeAttribute("printer-resolution-default", ipp.TagResolution, resolution),
		ipp.MakeAttribute("printer-resolution-supported", ipp.TagResolution, resolution),
		ipp.MakeAttribute("pwg-raster-document-resolution-supported", ipp.TagResolution, resolution),
		textAttr("pwg-raster-document-type-supported", ipp.TagKeyword, "black_1", "sgray_8", "srgb_8"),
		textAttr("pwg-raster-document-sheet-back", ipp.TagKeyword, "normal"),
	}
}

type limitedIPPHeader struct {
	reader *bufio.Reader
	left   int
}

func (r *limitedIPPHeader) Read(data []byte) (int, error) {
	if r.left == 0 && len(data) != 0 {
		return 0, errors.New("IPP attribute section too large")
	}
	n, err := r.reader.Read(data[:min(r.left, len(data))])
	r.left -= n
	return n, err
}
