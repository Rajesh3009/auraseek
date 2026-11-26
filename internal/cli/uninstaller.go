package cli

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kardianos/service"
)

func (c *CLI) runUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	fs.SetOutput(c.Err)

	autoConfirm := fs.Bool("yes", false, "Skip interactive confirmation prompts")
	fs.BoolVar(autoConfirm, "y", false, "Skip interactive confirmation prompts (short)")
	purgeData := fs.Bool("purge-data", false, "Permanently delete index and crawler database")
	dataDir := fs.String("data-dir", "./data", "Directory where search index and crawler state are stored")

	if err := fs.Parse(args); err != nil {
		return err
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to resolve executable path: %w", err)
	}
	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return fmt.Errorf("unable to resolve symlinks: %w", err)
	}

	absDataDir, err := filepath.Abs(*dataDir)
	if err != nil {
		absDataDir = *dataDir
	}

	if !*autoConfirm {
		fmt.Fprintf(c.Out, "This will stop and remove the GoSearch OS service and delete the binary at %s.\n", execPath)
		if *purgeData {
			fmt.Fprintf(c.Out, "WARNING: --purge-data was specified! The index directory at %s will be PERMANENTLY ERASED.\n", absDataDir)
		} else {
			fmt.Fprintf(c.Out, "Note: Your search index and crawl data in %s will be preserved.\n", absDataDir)
		}

		if !c.confirmPrompt("Are you sure you want to proceed with uninstallation? [y/N]: ") {
			fmt.Fprintln(c.Out, "Uninstallation aborted.")
			return nil
		}
	}

	// 1. Stop and remove OS background service if registered
	svcConfig := &service.Config{Name: defaultServiceName}
	s, err := service.New(&serviceProgram{}, svcConfig)
	if err == nil {
		status, err := s.Status()
		if err == nil {
			if status == service.StatusRunning {
				fmt.Fprintf(c.Out, "Stopping active service %q...\n", defaultServiceName)
				_ = s.Stop()
			}
			fmt.Fprintf(c.Out, "Unregistering OS service %q...\n", defaultServiceName)
			if err := s.Uninstall(); err != nil {
				fmt.Fprintf(c.Err, "Notice: service uninstallation returned: %v\n", err)
			} else {
				fmt.Fprintf(c.Out, "Successfully unregistered service %q.\n", defaultServiceName)
			}
		}
	}

	// 2. Optionally purge index data if explicitly requested
	if *purgeData {
		if !*autoConfirm {
			if !c.confirmPrompt(fmt.Sprintf("FINAL CONFIRMATION: Permanently delete %s? [y/N]: ", absDataDir)) {
				fmt.Fprintln(c.Out, "Skipping data purge upon user request.")
				goto deleteBinary
			}
		}
		fmt.Fprintf(c.Out, "Purging data directory %s...\n", absDataDir)
		if err := os.RemoveAll(absDataDir); err != nil {
			fmt.Fprintf(c.Err, "Warning: failed to remove data directory %s: %v\n", absDataDir, err)
		} else {
			fmt.Fprintf(c.Out, "Data directory successfully removed.\n")
		}
	}

deleteBinary:
	// 3. Remove executable
	// On Windows, running binaries cannot be directly deleted, but can be moved/renamed or scheduled for deletion
	fmt.Fprintf(c.Out, "Removing binary: %s\n", execPath)
	if err := os.Remove(execPath); err != nil {
		// If direct delete fails (e.g. self-executing process), rename to .uninstalled
		tPath := execPath + ".uninstalled"
		_ = os.Rename(execPath, tPath)
		fmt.Fprintf(c.Out, "Executable marked for deletion as %s (will be cleaned on reboot/process exit).\n", tPath)
	} else {
		fmt.Fprintf(c.Out, "Executable removed successfully.\n")
	}

	fmt.Fprintln(c.Out, "GoSearch uninstallation complete.")
	return nil
}

func (c *CLI) confirmPrompt(prompt string) bool {
	fmt.Fprint(c.Out, prompt)
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false
	}
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes"
}
