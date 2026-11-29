package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
	"github.com/suppressio/aipermiler/gocore/internal/config"
	"github.com/suppressio/aipermiler/gocore/internal/service"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// defaultStartTimeout bounds how long install and start wait for the API.
const defaultStartTimeout = 15 * time.Second

// runService dispatches `service <action>` (#286, #371). Every action works
// on the caller's own service: the OS's per-user manager and the caller's config folder.
func runService(env Env, args []string, jsonMode bool) int {
	if len(args) == 0 {
		return usageError(env, jsonMode, "service needs install, uninstall, start, stop, status or autostart")
	}
	switch args[0] {
	case "stop":
		return runStop(env, args[1:], jsonMode)
	case "install", "start":
		return runStartLike(env, args[0], args[1:], jsonMode)
	case "uninstall":
		return runUninstall(env, args[1:], jsonMode)
	case "status":
		return runStatus(env, args[1:], jsonMode)
	case "autostart":
		return runAutostart(env, args[1:], jsonMode)
	default:
		return usageError(env, jsonMode, "service needs install, uninstall, start, stop, status or autostart")
	}
}

// serviceTools are what every action needs: the manager, the config folder,
// the detached start.
type serviceTools struct {
	manager autostart.Manager
	dir     string
	detach  func() error
	ctx     context.Context
}

func newServiceTools(env Env) (serviceTools, error) {
	dir, err := config.Dir()
	if err != nil {
		return serviceTools{}, err
	}
	tools := serviceTools{manager: env.ServiceManager, dir: dir, detach: env.Detach, ctx: env.Context}
	if tools.ctx == nil {
		tools.ctx = context.Background()
	}
	if tools.manager == nil {
		if tools.manager, err = autostart.New(); err != nil {
			return serviceTools{}, err
		}
	}
	if tools.detach == nil {
		tools.detach = func() error {
			exe, err := autostart.Executable()
			if err != nil {
				return err
			}
			return autostart.Detach(exe)
		}
	}
	return tools, nil
}

// parseServiceFlags parses `--json` (and `--timeout` when wanted) with no
// positional argument beyond `positional`.
func parseServiceFlags(env Env, name string, args []string, jsonMode *bool, withTimeout bool, positional int) (time.Duration, []string, int, bool) {
	flags := newFlags("service " + name)
	jsonFlag := flags.Bool("json", false, "Print the versioned JSON document")
	timeout := defaultStartTimeout
	if withTimeout {
		flags.DurationVar(&timeout, "timeout", defaultStartTimeout, "How long to wait for the service to answer")
	}
	// Positional arguments and flags in any order (`autostart on --json`,
	// `autostart --json on`): flag.Parse stops at the first non-flag.
	rest := args
	var values []string
	for {
		if err := flags.Parse(rest); err != nil {
			return 0, nil, flagError(env, *jsonMode, err), false
		}
		if flags.NArg() == 0 {
			break
		}
		values, rest = append(values, flags.Arg(0)), flags.Args()[1:]
	}
	if len(values) != positional {
		return 0, nil, usageError(env, *jsonMode, "Unexpected arguments"), false
	}
	*jsonMode = *jsonFlag
	if timeout <= 0 || timeout > maxStopTimeout {
		return 0, nil, usageError(env, *jsonMode, fmt.Sprintf("Timeout must be positive and at most %s", maxStopTimeout)), false
	}
	return timeout, values, 0, true
}

// printStatus writes `{schemaVersion, status}` or the text line.
func printStatus(env Env, jsonMode bool, status, text string, code int) int {
	if jsonMode {
		return outputResult(env, json.NewEncoder(env.Stdout).Encode(struct {
			SchemaVersion int    `json:"schemaVersion"`
			Status        string `json:"status"`
		}{usage.SchemaVersion, status}), code)
	}
	_, err := fmt.Fprintln(env.Stdout, text)
	return outputResult(env, err, code)
}

// runStartLike is `service install` (register, then start) and `service start`
// (through the manager when registered, otherwise detached). Both return once
// the API answers: a service that already answers is not started again.
func runStartLike(env Env, action string, args []string, jsonMode bool) int {
	timeout, _, code, ok := parseServiceFlags(env, action, args, &jsonMode, true, 0)
	if !ok {
		return code
	}
	tools, err := newServiceTools(env)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	if action == "install" {
		stopped, code, ok := tools.stopUnmanaged(env, jsonMode)
		if !ok {
			return code
		}
		if err := tools.manager.Install(tools.ctx); err != nil {
			// Never leave the user without the core this install stopped.
			if stopped {
				if restartErr := tools.detach(); restartErr != nil {
					err = fmt.Errorf("%w (and the core it stopped could not be started again: %w)", err, restartErr)
				}
			}
			return stopFailure(env, jsonMode, err)
		}
	}
	probe, err := service.ProbeService(tools.ctx, tools.dir)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	// Running but not answering yet: a service starting (or stopping) holds the
	// lock; wait for it rather than starting a second one.
	if !probe.Running {
		if err := tools.start(); err != nil {
			return stopFailure(env, jsonMode, err)
		}
	}
	if _, ok := service.WaitAnswering(tools.ctx, tools.dir, timeout); !ok {
		return printStatus(env, jsonMode, "timeout", "The service did not answer in time", ExitStopTimeout)
	}
	return printStatus(env, jsonMode, "running", "The service is running", ExitOK)
}

// stopUnmanaged stops, before an install, a core the manager does not run (a
// detached `service start`, a `serve` by hand, the 0.6.x core still running when
// the core package's postinst installs, #373): it holds the lock, so the
// manager's own core would exit 3 and stay down (systemd does not restart exit
// 3), and nothing would restart the other one. A core the manager runs is left
// alone. On Windows nothing runs the core after login, so a running core is
// stopped and started again.
// It reports whether it stopped one, so a failed install can start it again.
func (tools serviceTools) stopUnmanaged(env Env, jsonMode bool) (bool, int, bool) {
	state, err := tools.manager.State(tools.ctx)
	if err != nil {
		return false, stopFailure(env, jsonMode, err), false
	}
	if state.Active {
		return false, 0, true
	}
	result, err := service.Stop(tools.ctx, service.StopOptions{Dir: tools.dir})
	if err != nil {
		return false, stopFailure(env, jsonMode, err), false
	}
	switch result {
	case service.StopTimeout:
		return false, printStatus(env, jsonMode, "timeout", "The running service did not stop in time: nothing was installed", ExitStopTimeout), false
	case service.StopStopped:
		return true, 0, true
	default:
		return false, 0, true
	}
}

func (tools serviceTools) start() error {
	state, err := tools.manager.State(tools.ctx)
	if err != nil {
		return err
	}
	if state.Installed {
		return tools.manager.Start(tools.ctx)
	}
	return tools.detach()
}

// runUninstall stops the service (a planned stop through the API, so a manager
// that restarts on failure does not restart it) and removes the registration.
func runUninstall(env Env, args []string, jsonMode bool) int {
	_, _, code, ok := parseServiceFlags(env, "uninstall", args, &jsonMode, false, 0)
	if !ok {
		return code
	}
	tools, err := newServiceTools(env)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	state, err := tools.manager.State(tools.ctx)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	if !state.Installed {
		return printStatus(env, jsonMode, "not_installed", "The service is not installed", ExitNotInstalled)
	}
	stopped, err := service.Stop(tools.ctx, service.StopOptions{Dir: tools.dir})
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	if stopped == service.StopTimeout {
		return printStatus(env, jsonMode, "timeout", "The service did not stop in time: the registration is left in place", ExitStopTimeout)
	}
	if err := tools.manager.Uninstall(tools.ctx); err != nil && !errors.Is(err, autostart.ErrNotInstalled) {
		return stopFailure(env, jsonMode, err)
	}
	text := "The service is uninstalled"
	if state.Packaged {
		text = "The service is disabled (its unit belongs to the core package)"
	}
	return printStatus(env, jsonMode, "uninstalled", text, ExitOK)
}

func runAutostart(env Env, args []string, jsonMode bool) int {
	_, values, code, ok := parseServiceFlags(env, "autostart", args, &jsonMode, false, 1)
	if !ok {
		return code
	}
	if values[0] != "on" && values[0] != "off" {
		return usageError(env, jsonMode, "autostart needs on or off")
	}
	tools, err := newServiceTools(env)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	err = tools.manager.SetAutostart(tools.ctx, values[0] == "on")
	if errors.Is(err, autostart.ErrNotInstalled) {
		return printStatus(env, jsonMode, "not_installed", "The service is not installed", ExitNotInstalled)
	}
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	return printStatus(env, jsonMode, values[0], "The service starts at login: "+values[0], ExitOK)
}

// runStatus reports the registration (from the manager) and whether a service
// runs (from the service itself, so a core started by hand counts too).
func runStatus(env Env, args []string, jsonMode bool) int {
	_, _, code, ok := parseServiceFlags(env, "status", args, &jsonMode, false, 0)
	if !ok {
		return code
	}
	tools, err := newServiceTools(env)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	state, err := tools.manager.State(tools.ctx)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	probe, err := service.ProbeService(tools.ctx, tools.dir)
	if err != nil {
		return stopFailure(env, jsonMode, err)
	}
	code = ExitNotRunning
	if probe.Running {
		code = ExitOK
	}
	var version, address *string
	if probe.Answering {
		v, a := probe.Version, net.JoinHostPort("127.0.0.1", strconv.Itoa(probe.Port))
		version, address = &v, &a
	}
	if jsonMode {
		return outputResult(env, json.NewEncoder(env.Stdout).Encode(struct {
			SchemaVersion int     `json:"schemaVersion"`
			Manager       string  `json:"manager"`
			Installed     bool    `json:"installed"`
			Packaged      bool    `json:"packaged"`
			Autostart     bool    `json:"autostart"`
			Running       bool    `json:"running"`
			Answering     bool    `json:"answering"`
			Version       *string `json:"version"`
			Address       *string `json:"address"`
		}{usage.SchemaVersion, state.Manager, state.Installed, state.Packaged, state.Autostart, probe.Running, probe.Answering, version, address}), code)
	}
	installed := "not installed"
	switch {
	case state.Installed && state.Packaged:
		installed = "installed (core package)"
	case state.Installed:
		installed = "installed"
	}
	running := "not running"
	switch {
	case probe.Answering:
		running = fmt.Sprintf("running, version %s, at %s", *version, *address)
	case probe.Running:
		running = "running, not answering yet (starting or stopping)"
	}
	_, err = fmt.Fprintf(env.Stdout, "Service (%s): %s, start at login %s, %s\n", state.Manager, installed, onOff(state.Autostart), running)
	return outputResult(env, err, code)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
