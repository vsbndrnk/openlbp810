package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
)

type windowsPrintService struct{}

func runWindowsService() error {
	ok, err := svc.IsWindowsService()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("use 'serve' to run outside the Windows Service Control Manager")
	}
	return svc.Run("OpenCAPT", windowsPrintService{})
}

func (windowsPrintService) Execute(_ []string, controls <-chan svc.ChangeRequest, states chan<- svc.Status) (bool, uint32) {
	states <- svc.Status{State: svc.StartPending}
	path, err := os.Executable()
	if err != nil {
		return true, 1
	}
	file, err := os.OpenFile(filepath.Join(filepath.Dir(path), "service.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return true, 2
	}
	defer file.Close()
	log.SetOutput(file)
	server, printer := newIPPServer(func(pages []pbmPage, canceled func() bool, progress func(int)) error {
		return sendDocument(pages, false, file, canceled, progress)
	})
	listener, err := net.Listen("tcp", ippAddr)
	if err != nil {
		log.Printf("Listen at %s: %v", ippAddr, err)
		return true, 3
	}
	exited := make(chan error, 1)
	go func() { exited <- server.Serve(listener) }()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	states <- running
	log.Printf("%s %s service started at %s", appName, appVersion, ippAddr)

	for {
		select {
		case err := <-exited:
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("IPP service: %v", err)
				return true, 4
			}
			return false, 0
		case request, ok := <-controls:
			if !ok || request.Cmd == svc.Stop || request.Cmd == svc.Shutdown {
				states <- svc.Status{State: svc.StopPending, WaitHint: 20000, CheckPoint: 1}
				printer.mu.Lock()
				printer.stopping = true
				printer.mu.Unlock()
				deadline := time.Now().Add(12 * time.Second)
				for {
					printer.mu.Lock()
					active := printer.active != 0
					printer.mu.Unlock()
					if !active || time.Now().After(deadline) {
						break
					}
					time.Sleep(200 * time.Millisecond)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
				if err := server.Shutdown(ctx); err != nil {
					log.Printf("IPP shutdown: %v", err)
					_ = server.Close()
				}
				cancel()
				return false, 0
			}
			if request.Cmd == svc.Interrogate {
				states <- running
			}
		}
	}
}
