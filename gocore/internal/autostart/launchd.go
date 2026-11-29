package autostart

import (
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AgentLabel is the launchd agent's label, also its plist's name.
const AgentLabel = "com.suppressio.aipermiler.core"

type launchd struct{ env Env }

// NewLaunchd returns the macOS manager: a launchd agent in ~/Library/LaunchAgents.
// Not yet tested on a real Mac (#375).
func NewLaunchd(env Env) Manager { return launchd{env} }

func (l launchd) plist() string   { return filepath.Join(l.env.UnitDir, AgentLabel+".plist") }
func (l launchd) domain() string  { return "gui/" + strconv.Itoa(l.env.UID) }
func (l launchd) service() string { return l.domain() + "/" + AgentLabel }

func (l launchd) launchctl(ctx context.Context, args ...string) (string, error) {
	return l.env.Run.Run(ctx, "launchctl", args...)
}

// AgentPlist is the agent for a binary. With autostart on it starts at load
// (login) and is restarted after a failure; off, it is only started on demand.
func AgentPlist(exe, logDir, configDir string, autostart bool) string {
	e := html.EscapeString
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0"><dict>`)
	b.WriteString("<key>Label</key><string>" + AgentLabel + "</string>")
	b.WriteString("<key>ProgramArguments</key><array><string>" + e(exe) + "</string><string>serve</string></array>")
	if configDir != "" {
		b.WriteString("<key>EnvironmentVariables</key><dict><key>AIPERMILER_CONFIG_DIR</key><string>" + e(configDir) + "</string></dict>")
	}
	if autostart {
		b.WriteString("<key>RunAtLoad</key><true/>")
		b.WriteString("<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>")
	} else {
		b.WriteString("<key>RunAtLoad</key><false/>")
	}
	b.WriteString("<key>ProcessType</key><string>Background</string>")
	b.WriteString("<key>StandardErrorPath</key><string>" + e(filepath.Join(logDir, "aipermiler-core.log")) + "</string>")
	b.WriteString("</dict></plist>\n")
	return b.String()
}

func (l launchd) Install(ctx context.Context) error {
	if temporaryLocation(l.env.Exe) {
		return ErrTemporaryLocation
	}
	if err := writeFileAtomic(l.plist(), []byte(AgentPlist(l.env.Exe, l.env.LogDir, l.env.ConfigDir, true))); err != nil {
		return err
	}
	// A loaded agent keeps its old definition: unload it first (an agent that is
	// not loaded makes bootout fail, which is fine).
	_, _ = l.launchctl(ctx, "bootout", l.service())
	return l.bootstrap(ctx)
}

// bootstrapAttempts and bootstrapRetryDelay: bootout returns before launchd has
// removed the old job, and a bootstrap in that moment fails ("5: Input/output
// error"), so it is tried again for a little while.
var (
	bootstrapAttempts   = 5
	bootstrapRetryDelay = 300 * time.Millisecond
)

func (l launchd) bootstrap(ctx context.Context) error {
	var err error
	for attempt := range bootstrapAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%w (last attempt: %w)", ctx.Err(), err)
			case <-time.After(bootstrapRetryDelay):
			}
		}
		if _, err = l.launchctl(ctx, "bootstrap", l.domain(), l.plist()); err == nil {
			return nil
		}
	}
	return err
}

func (l launchd) Uninstall(ctx context.Context) error {
	if !exists(l.plist()) {
		return ErrNotInstalled
	}
	_, _ = l.launchctl(ctx, "bootout", l.service())
	if err := os.Remove(l.plist()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", l.plist(), err)
	}
	return nil
}

func (l launchd) Start(ctx context.Context) error {
	if !exists(l.plist()) {
		return ErrNotInstalled
	}
	if _, err := l.launchctl(ctx, "kickstart", l.service()); err == nil {
		return nil
	}
	// Not loaded (booted out, or not loaded at this login): load it, then start.
	_, _ = l.launchctl(ctx, "bootstrap", l.domain(), l.plist())
	_, err := l.launchctl(ctx, "kickstart", l.service())
	return err
}

// SetAutostart rewrites the plist only: it takes effect at the next login, and
// a running core is not stopped (a reload would stop it).
func (l launchd) SetAutostart(_ context.Context, on bool) error {
	if !exists(l.plist()) {
		return ErrNotInstalled
	}
	return writeFileAtomic(l.plist(), []byte(AgentPlist(l.env.Exe, l.env.LogDir, l.env.ConfigDir, on)))
}

func (l launchd) State(ctx context.Context) (State, error) {
	data, err := os.ReadFile(l.plist())
	if errors.Is(err, os.ErrNotExist) {
		return State{Manager: "launchd"}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read %s: %w", l.plist(), err)
	}
	// launchctl print fails for an agent that is not loaded: not active, not an error.
	out, err := l.launchctl(ctx, "print", l.service())
	var exitErr *ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return State{}, err
	}
	active := err == nil && strings.Contains(out, "state = running")
	return State{Manager: "launchd", Installed: true, Autostart: strings.Contains(string(data), "<key>RunAtLoad</key><true/>"), Active: active}, nil
}
