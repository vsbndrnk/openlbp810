package main

/*
#cgo CFLAGS: -I${SRCDIR}/../../native
#cgo windows,amd64 LDFLAGS: -L${SRCDIR}/../../build/native -lopencapt_native -lcapt -lsetupapi -static -lstdc++
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"time"
	"unsafe"
)

func nativeResult(code C.int, message *C.CaptMessage, out io.Writer) error {
	text := C.GoString(&message.text[0])
	if code != 0 {
		return errors.New(text)
	}
	if text != "" {
		_, err := fmt.Fprintln(out, text)
		return err
	}
	return nil
}

var nativeRevision = "unknown"
var appVersion = "0.1.2-dev"

func run(args []string, out io.Writer) error {
	usage := errors.New("usage: opencapt version | devices | status | print [--dry-run] <page.pbm> | serve [--dry-run] | service")
	if len(args) == 0 || (args[0] != "print" && args[0] != "serve" && len(args) != 1) {
		return usage
	}
	var message C.CaptMessage
	switch args[0] {
	case "version":
		_, err := fmt.Fprintf(out, "%s %s (native %s)\n", appName, appVersion, nativeRevision)
		return err
	case "devices":
		return nativeResult(C.capt_devices(&message), &message, out)
	case "status":
		return nativeResult(C.capt_status(&message), &message, out)
	case "service":
		return runWindowsService()
	case "serve":
		flags := flag.NewFlagSet("serve", flag.ContinueOnError)
		dryRun := flags.Bool("dry-run", false, "validate jobs without printing")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return usage
		}
		return serveIPP(func(pages []pbmPage, canceled func() bool, progress func(int)) error {
			return sendDocument(pages, *dryRun, out, canceled, progress)
		})
	case "print":
		flags := flag.NewFlagSet("print", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		dryRun := flags.Bool("dry-run", false, "verify raster without opening USB")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 1 {
			return usage
		}
		page, err := readPBM(flags.Arg(0))
		if err != nil {
			return err
		}
		return sendPage(page, *dryRun, out)
	default:
		return usage
	}
}

func sendPage(page pbmPage, dryRun bool, out io.Writer) error {
	var message C.CaptMessage
	raster := (*C.uint8_t)(unsafe.Pointer(&page.raster[0]))
	size := C.size_t(len(page.raster))
	width, height := C.uint32_t(page.width), C.uint32_t(page.height)
	if !dryRun {
		return nativeResult(C.capt_print(raster, size, width, height, &message), &message, out)
	}
	var compressed C.size_t
	if err := nativeResult(C.capt_check_raster(raster, size, width, height, &compressed, &message), &message, out); err != nil {
		return err
	}
	_, err := fmt.Fprintf(out, "SCoA round-trip OK: %dx%d, %d raster bytes, %d compressed bytes\n",
		page.width, page.height, size, compressed)
	return err
}

var errPrintCanceled = errors.New("print job canceled")
var printerUSB sync.Mutex

func sendDocument(pages []pbmPage, dryRun bool, out io.Writer, canceled func() bool, progress func(int)) error {
	if canceled() {
		return errPrintCanceled
	}
	if dryRun {
		for i, page := range pages {
			if canceled() {
				return errPrintCanceled
			}
			if err := sendPage(page, true, out); err != nil {
				return fmt.Errorf("page %d: %w", i+1, err)
			}
			progress(i + 1)
		}
		return nil
	}

	printerUSB.Lock()
	defer printerUSB.Unlock()
	if canceled() {
		return errPrintCanceled
	}

	var message C.CaptMessage
	var session *C.CaptPrintSession
	code := C.capt_begin_document(&session, &message)
	if reason := nativeWaitReason(code); reason != "" {
		return &printerWait{reason: reason, detail: C.GoString(&message.text[0])}
	}
	if err := nativeResult(code, &message, out); err != nil {
		return err
	}
	defer C.capt_close_document(session)

	var confirmed C.uint32_t
	submitted := 0
	for i, page := range pages {
		if canceled() {
			break
		}
		raster := (*C.uint8_t)(unsafe.Pointer(&page.raster[0]))
		start := time.Now()
		code := C.capt_send_page(session, raster, C.size_t(len(page.raster)),
			C.uint32_t(page.width), C.uint32_t(page.height), &confirmed, &message)
		progress(int(confirmed))
		if err := nativeResult(code, &message, out); err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}
		submitted++
		log.Printf("CAPT page %d/%d transferred in %s (%d confirmed)", submitted, len(pages),
			time.Since(start).Round(time.Millisecond), confirmed)
	}
	code = C.capt_finish_document(session, &confirmed, &message)
	progress(int(confirmed))
	if err := nativeResult(code, &message, out); err != nil {
		return err
	}
	if submitted != len(pages) {
		return errPrintCanceled
	}
	return nil
}

func readDeviceStatus() deviceStatus {
	if printerUSB.TryLock() {
		C.capt_refresh_snapshot()
		printerUSB.Unlock()
	}
	snapshot := C.capt_read_snapshot()
	state := "unknown"
	switch snapshot.state {
	case C.CAPT_MONITOR_READY:
		state = "ready"
	case C.CAPT_MONITOR_PRINTING:
		state = "printing"
	case C.CAPT_MONITOR_WAITING:
		state = "waiting"
	case C.CAPT_MONITOR_JAM:
		state = "jam"
	case C.CAPT_MONITOR_NO_PAPER:
		state = "no-paper"
	case C.CAPT_MONITOR_COVER:
		state = "cover-open"
	case C.CAPT_MONITOR_NO_CARTRIDGE:
		state = "no-cartridge"
	case C.CAPT_MONITOR_OFFLINE:
		state = "offline"
	case C.CAPT_MONITOR_ERROR:
		state = "error"
	}
	return deviceStatus{
		State: state, Paper: int(snapshot.paper),
		documentActive: snapshot.document_active != 0, confirmed: int(snapshot.confirmed),
	}
}

func nativeWaitReason(code C.int) string {
	switch code {
	case C.CAPT_WAIT_READY:
		return "other"
	case C.CAPT_WAIT_MEDIA:
		return "media-empty"
	case C.CAPT_WAIT_JAM:
		return "media-jam"
	case C.CAPT_WAIT_COVER:
		return "door-open"
	case C.CAPT_WAIT_OFFLINE:
		return "connecting-to-device"
	case C.CAPT_WAIT_CARTRIDGE:
		return "marker-supply-empty"
	default:
		return ""
	}
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
