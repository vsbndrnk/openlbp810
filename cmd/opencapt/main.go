package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

var nativeRevision = "unknown"
var appVersion = "0.1.8-dev"

func run(args []string, out io.Writer) error {
	usage := errors.New("usage: opencapt version | devices | status | print [--dry-run] <page.pbm> | serve [--dry-run] | service")
	if len(args) == 0 || (args[0] != "print" && args[0] != "serve" && len(args) != 1) {
		return usage
	}
	switch args[0] {
	case "version":
		_, err := fmt.Fprintf(out, "%s %s (native %s)\n", appName, appVersion, nativeRevision)
		return err
	case "devices":
		return listDevices(out)
	case "status":
		return showDeviceStatus(out)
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
		if *dryRun {
			return checkRaster(page, out)
		}
		return sendDocument([]pbmPage{page}, false, out, func() bool { return false }, func(int) {})
	default:
		return usage
	}
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
