package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

// Current semantic version and build metadata
var (
	Version   = "v1.2.0"
	Commit    = "HEAD"
	BuildDate = "2026-11-26"
)

// ServerOptions holds parameters required to launch the GoSearch engine
type ServerOptions struct {
	Port           int
	DataDir        string
	DisableDynamic bool
}

// ServerStarter is a function callback that starts the GoSearch web and crawler engine
type ServerStarter func(ctxCtx interface{}, opts ServerOptions, onReady func()) error

// CLI coordinates dispatching subcommands and flags
type CLI struct {
	Out           io.Writer
	Err           io.Writer
	StartServerFn func(opts ServerOptions) error
}

// New creates a new CLI coordinator with default standard outputs
func New() *CLI {
	return &CLI{
		Out: os.Stdout,
		Err: os.Stderr,
	}
}

// Execute parses args and routes to the appropriate handler
func (c *CLI) Execute(args []string) error {
	if len(args) == 0 {
		return c.runDefault(args)
	}

	subcmd := args[0]
	// Handle flags passed directly without a subcommand (e.g. search-engine -port 9000)
	if len(subcmd) > 0 && subcmd[0] == '-' {
		return c.runDefault(args)
	}

	switch subcmd {
	case "run", "start-foreground":
		return c.runDefault(args[1:])
	case "service":
		return c.runService(args[1:])
	case "update":
		return c.runUpdate(args[1:])
	case "uninstall":
		return c.runUninstall(args[1:])
	case "version", "-v", "--version":
		fmt.Fprintf(c.Out, "GoSearch %s (commit %s, built %s)\n", Version, Commit, BuildDate)
		return nil
	case "help", "-h", "--help":
		c.printHelp()
		return nil
	default:
		return fmt.Errorf("unknown command %q. Run 'search-engine help' for available commands", subcmd)
	}
}

func (c *CLI) runDefault(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(c.Err)

	port := fs.Int("port", 8080, "HTTP server listening port")
	dataDir := fs.String("data-dir", "./data", "Directory to store Bluge index and bbolt crawler state")
	disableDynamic := fs.Bool("no-dynamic", false, "Disable dynamic headless browser (chromedp)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	opts := ServerOptions{
		Port:           *port,
		DataDir:        *dataDir,
		DisableDynamic: *disableDynamic,
	}

	if c.StartServerFn != nil {
		return c.StartServerFn(opts)
	}
	return nil
}

func (c *CLI) printHelp() {
	helpText := `GoSearch - Pure Go Full-Text Search Engine & Web Crawler

Usage:
  search-engine [command] [flags]

Available Commands:
  run            Start the GoSearch server in foreground (default)
  service        Manage GoSearch as an OS background service (install, start, stop, status, uninstall)
  update         Check for releases and perform atomic self-update
  uninstall      Remove the OS service and installed binary
  version        Display version and build information
  help           Show help for commands

Run Flags (or when no command is specified):
  -port int           HTTP server listening port (default: 8080)
  -data-dir string    Data directory for Bluge index and bbolt database (default: "./data")
  -no-dynamic         Disable headless browser dynamic rendering (chromedp)

Service Commands:
  search-engine service install [-port ...] [-data-dir ...] [-no-dynamic]
  search-engine service start
  search-engine service stop
  search-engine service restart
  search-engine service status
  search-engine service uninstall

Update Flags:
  --check             Query available updates without downloading or applying
  --version string    Install a specific version tag (e.g. v1.2.0)
  --repo string       GitHub repository (default: "owner/search_engine_go")
  --force             Force re-download and apply even if version matches

Uninstall Flags:
  -y, --yes           Skip confirmation prompts (non-interactive mode)
  --purge-data        Also permanently delete index and state database in data-dir
`
	fmt.Fprint(c.Out, helpText)
}
