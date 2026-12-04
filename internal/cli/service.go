package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/kardianos/service"
)

const (
	defaultServiceName = "AuraSeek"
	defaultDisplayName = "AuraSeek Web Engine"
	defaultDescription = "Pure Go Full-Text Search Engine & Hybrid Web Crawler"
)

// serviceProgram implements service.Interface for kardianos/service
type serviceProgram struct {
	opts       ServerOptions
	startFn    func(opts ServerOptions) error
	exitSignal chan struct{}
}

func (p *serviceProgram) Start(s service.Service) error {
	p.exitSignal = make(chan struct{})
	go func() {
		if p.startFn != nil {
			_ = p.startFn(p.opts)
		}
		close(p.exitSignal)
	}()
	return nil
}

func (p *serviceProgram) Stop(s service.Service) error {
	return nil
}

func (c *CLI) runService(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing service action. Usage: auraseek service [install|start|stop|restart|status|uninstall]")
	}

	action := args[0]
	actionArgs := args[1:]

	fs := flag.NewFlagSet("service "+action, flag.ContinueOnError)
	fs.SetOutput(c.Err)

	port := fs.Int("port", 8080, "HTTP server listening port")
	dataDir := fs.String("data-dir", "./data", "Directory to store Bluge index and bbolt crawler state")
	disableDynamic := fs.Bool("no-dynamic", false, "Disable dynamic headless browser (chromedp)")

	if err := fs.Parse(actionArgs); err != nil {
		return err
	}

	flagsExplicitlySet := false
	fs.Visit(func(f *flag.Flag) {
		flagsExplicitlySet = true
	})

	// Resolve absolute path for data-dir so service running under system account finds it reliably
	absDataDir, err := filepath.Abs(*dataDir)
	if err != nil {
		absDataDir = *dataDir
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to determine executable path: %w", err)
	}
	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return fmt.Errorf("unable to resolve symlinks: %w", err)
	}

	// Prepare service launch arguments
	svcArgs := []string{
		"run",
		"-port", strconv.Itoa(*port),
		"-data-dir", absDataDir,
	}
	if *disableDynamic {
		svcArgs = append(svcArgs, "-no-dynamic")
	}

	svcConfig := &service.Config{
		Name:        defaultServiceName,
		DisplayName: defaultDisplayName,
		Description: defaultDescription,
		Arguments:   svcArgs,
		Executable:  execPath,
	}
	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		svcConfig.Option = service.KeyValue{
			"UserService": true,
		}
	}

	prog := &serviceProgram{
		opts: ServerOptions{
			Port:           *port,
			DataDir:        absDataDir,
			DisableDynamic: *disableDynamic,
		},
		startFn: c.StartServerFn,
	}

	s, err := service.New(prog, svcConfig)
	if err != nil {
		return fmt.Errorf("failed to initialize service manager: %w", err)
	}

	switch action {
	case "install":
		if err := os.MkdirAll(absDataDir, 0755); err != nil {
			return fmt.Errorf("failed to prepare data directory %s: %w", absDataDir, err)
		}
		if err := s.Install(); err != nil {
			return fmt.Errorf("failed to install service %s: %w (ensure administrative/root privileges)", svcConfig.Name, err)
		}
		fmt.Fprintf(c.Out, "Successfully registered service %q.\n", svcConfig.DisplayName)
		fmt.Fprintf(c.Out, "Binary path: %s\n", execPath)
		fmt.Fprintf(c.Out, "Port: %d | Data Dir: %s\n", *port, absDataDir)
		fmt.Fprintf(c.Out, "To start now: auraseek service start\n")
		return nil

	case "uninstall", "remove":
		_ = s.Stop()
		if err := s.Uninstall(); err != nil {
			return fmt.Errorf("failed to uninstall service %s: %w", svcConfig.Name, err)
		}
		fmt.Fprintf(c.Out, "Successfully uninstalled service %q.\n", svcConfig.Name)
		return nil

	case "start":
		if flagsExplicitlySet {
			_ = s.Stop()
			_ = s.Uninstall()
			_ = os.MkdirAll(absDataDir, 0755)
			if err := s.Install(); err != nil {
				return fmt.Errorf("failed to update service %s with new flags: %w", svcConfig.Name, err)
			}
			fmt.Fprintf(c.Out, "Updated service %q configuration (Port: %d | Data Dir: %s).\n", svcConfig.Name, *port, absDataDir)
		}
		if err := s.Start(); err != nil {
			return fmt.Errorf("failed to start service: %w", err)
		}
		fmt.Fprintf(c.Out, "Service %q started successfully.\n", svcConfig.Name)
		return nil

	case "stop":
		if err := s.Stop(); err != nil {
			return fmt.Errorf("failed to stop service: %w", err)
		}
		fmt.Fprintf(c.Out, "Service %q stopped successfully.\n", svcConfig.Name)
		return nil

	case "restart":
		if flagsExplicitlySet {
			_ = s.Stop()
			_ = s.Uninstall()
			_ = os.MkdirAll(absDataDir, 0755)
			if err := s.Install(); err != nil {
				return fmt.Errorf("failed to update service %s with new flags: %w", svcConfig.Name, err)
			}
			fmt.Fprintf(c.Out, "Updated service %q configuration (Port: %d | Data Dir: %s).\n", svcConfig.Name, *port, absDataDir)
			if err := s.Start(); err != nil {
				return fmt.Errorf("failed to start service: %w", err)
			}
		} else {
			if err := s.Restart(); err != nil {
				return fmt.Errorf("failed to restart service: %w", err)
			}
		}
		fmt.Fprintf(c.Out, "Service %q restarted successfully.\n", svcConfig.Name)
		return nil

	case "status":
		status, err := s.Status()
		if err != nil {
			return fmt.Errorf("failed to query service status: %w", err)
		}
		var statusStr string
		switch status {
		case service.StatusRunning:
			statusStr = "Running"
		case service.StatusStopped:
			statusStr = "Stopped"
		default:
			statusStr = "Unknown"
		}
		fmt.Fprintf(c.Out, "Service %q Status: %s\n", svcConfig.Name, statusStr)
		return nil

	default:
		return fmt.Errorf("unknown service action %q. Choose from: install, start, stop, restart, status, uninstall", action)
	}
}
