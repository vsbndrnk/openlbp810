package main

import (
	"fmt"
	"time"

	ipp "github.com/OpenPrinting/goipp"
)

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
	case jobPaused:
		reason = "printer-stopped"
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
	if p.paused {
		if p.active != 0 {
			reason = "moving-to-paused"
		} else {
			state, reason = 5, "paused"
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
