package winservice

import (
	"context"
	"errors"

	"golang.org/x/sys/windows/svc"
)

type handler struct {
	run  func(context.Context) error
	errc chan error
}

func (h handler) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	done := make(chan error, 1)
	go func() { done <- h.run(ctx) }()
	for {
		select {
		case err := <-done:
			h.errc <- err
			if err != nil {
				return true, 1
			}
			return false, 0
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
			}
		}
	}
}

// runService runs under the service control manager. The service name is empty because the manager ignores
// it for a service in its own process.
func runService(run func(context.Context) error) error {
	h := handler{run: run, errc: make(chan error, 1)}
	err := svc.Run("", h)
	select {
	case runErr := <-h.errc:
		return errors.Join(runErr, err)
	default:
		return err
	}
}
