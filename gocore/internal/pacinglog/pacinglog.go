// Package pacinglog records what the pacing is computed from (#471, #512): the
// reads, the settings and the local tokens per day, as JSON lines in one file a
// month. The history in store.json keeps one point a day; with these lines the
// pacing can be computed again later with other constants (#473). Nothing in
// the core reads them back. docs/CORE-CLI.md describes the format.
package pacinglog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/insights"
	"github.com/suppressio/aipermiler/gocore/internal/store"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

const (
	folderName = "pacing-log"
	monthName  = "2006-01"
	extension  = ".jsonl"
)

// Log appends to the current month's file. A nil Log records nothing.
type Log struct {
	folder   string
	core     string
	location *time.Location

	mu sync.Mutex
	// settings is the last settings line written, without its time; nil until
	// the first one of this process.
	settings []byte
	// pruned is the day and retention of the last cleanup, countedOn the day of
	// the last days line.
	pruned, countedOn string
}

// New returns the log kept in configDir by a core of the given version. It
// touches no file; location is the local calendar of the months and the times.
func New(configDir, version string, location *time.Location) *Log {
	return &Log{folder: filepath.Join(configDir, folderName), core: version, location: location}
}

type settingsLine struct {
	Core          string              `json:"core"`
	Notifications store.Notifications `json:"notifications"`
	Accounts      []accountDoc        `json:"accounts"`
}

type accountDoc struct {
	ID            string         `json:"id"`
	Provider      string         `json:"provider"`
	Enabled       bool           `json:"enabled"`
	RenewalDay    int            `json:"renewalDay"`
	Schedule      store.Schedule `json:"schedule"`
	LocalInsights bool           `json:"localInsights"`
}

type readLine struct {
	Account              string      `json:"account"`
	SubscriptionRenewsAt *time.Time  `json:"subscriptionRenewsAt"`
	Windows              []windowDoc `json:"windows"`
	// Offers are the offers of the read (#545), omitted when there are none.
	Offers []usage.Offer `json:"offers,omitempty"`
}

type windowDoc struct {
	ID       string           `json:"id"`
	Kind     usage.PeriodType `json:"kind"`
	Length   *float64         `json:"length"`
	Unit     usage.Unit       `json:"unit"`
	Used     float64          `json:"used"`
	Total    *float64         `json:"total"`
	ResetsAt *time.Time       `json:"resetsAt"`
}

type daysLine struct {
	// From is the first day counted whole; the last one is the day before the line.
	From string   `json:"from"`
	Days []dayDoc `json:"days"`
}

type dayDoc struct {
	insights.DailyTokens
	FirstSession string `json:"firstSession,omitempty"`
}

// Read records a successful read of an account at the given time, after the
// settings of state when they are not the last ones written. Once a day it
// also deletes the months older than the state's retention.
func (l *Log) Read(at time.Time, state store.State, account string, values usage.Usage) error {
	if l == nil {
		return nil
	}
	settings := settingsLine{Core: l.core, Notifications: state.Settings.Notifications, Accounts: make([]accountDoc, 0, len(state.Accounts))}
	for _, a := range state.Accounts {
		settings.Accounts = append(settings.Accounts, accountDoc{
			ID: a.ID, Provider: a.Provider, Enabled: a.Enabled, RenewalDay: a.RenewalDay, Schedule: a.Schedule, LocalInsights: a.LocalInsights,
		})
	}
	line := readLine{Account: account, SubscriptionRenewsAt: values.SubscriptionRenewsAt, Windows: make([]windowDoc, 0, len(values.QuotaWindows)), Offers: values.Offers}
	for _, w := range values.QuotaWindows {
		line.Windows = append(line.Windows, windowDoc{
			ID: w.ID, Kind: w.PeriodType, Length: w.PeriodLength, Unit: w.Unit, Used: w.Used, Total: w.Total, ResetsAt: w.ResetsAt,
		})
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	settingsBody, err := json.Marshal(settings)
	if err != nil {
		return fmt.Errorf("encode pacing log settings: %w", err)
	}
	if err := l.append(at, "read", line, settingsBody); err != nil {
		return err
	}
	return l.prune(at, state.Settings.RetentionDays)
}

// LocalDays records the closed days of a count of the local sessions, with the
// first count of each local day: the session files behind it are deleted after
// a while (Claude Code's cleanupPeriodDays). The count starts WindowDays times
// 24 hours before at (insights.Compute), so its first day is not whole and is
// left out: the last line with a day must not have less of it. A day from From
// on that is not listed had no output tokens.
func (l *Log) LocalDays(at time.Time, result *insights.Result) error {
	if l == nil || result == nil {
		return nil
	}
	today := at.In(l.location).Format(time.DateOnly)
	partial := at.Add(-time.Duration(result.WindowDays) * 24 * time.Hour).In(l.location)
	line := daysLine{From: partial.AddDate(0, 0, 1).Format(time.DateOnly), Days: make([]dayDoc, 0, len(result.Daily))}
	for _, d := range result.Daily {
		if d.Date >= line.From && d.Date < today {
			line.Days = append(line.Days, dayDoc{DailyTokens: d, FirstSession: result.FirstSessionStartByDay[d.Date]})
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.countedOn == today {
		return nil
	}
	if err := l.append(at, "days", line, l.settings); err != nil {
		return err
	}
	l.countedOn = today
	return nil
}

// append adds one line to the month's file, after the settings when they
// changed or the file is new, so that each file can be read on its own.
// Called with l.mu held.
func (l *Log) append(at time.Time, kind string, body any, settings []byte) error {
	at = at.In(l.location)
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode pacing log line: %w", err)
	}
	if err := os.MkdirAll(l.folder, 0o700); err != nil {
		return fmt.Errorf("create pacing log folder: %w", err)
	}
	path := filepath.Join(l.folder, at.Format(monthName)+extension)
	file, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600) //nolint:gosec // a fixed name in the core's own folder
	if err != nil {
		return fmt.Errorf("open pacing log: %w", err)
	}
	empty, cut, err := ending(file)
	if err == nil {
		var out bytes.Buffer
		if cut {
			out.WriteByte('\n')
		}
		if settings != nil && (empty || !bytes.Equal(settings, l.settings)) {
			writeLine(&out, "settings", at, settings)
		}
		writeLine(&out, kind, at, encoded)
		_, err = file.Write(out.Bytes()) // one write: a crash cuts the last line at most
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write pacing log: %w", err)
	}
	l.settings = settings
	return nil
}

// writeLine writes body, a JSON object with at least one field, with its type
// and time in front.
func writeLine(out *bytes.Buffer, kind string, at time.Time, body []byte) {
	fmt.Fprintf(out, `{"type":%q,"at":%q,`, kind, at.Format(time.RFC3339Nano))
	out.Write(body[1:])
	out.WriteByte('\n')
}

// ending reports whether the file is empty, and whether its last line was cut
// by a crash or a full disk.
func ending(file *os.File) (empty, cut bool, err error) {
	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return err == nil, false, err
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, info.Size()-1); err != nil {
		return false, false, err
	}
	return false, last[0] != '\n', nil
}

// prune deletes the months that ended more than retentionDays ago, once a day
// and when the retention changes. Called with l.mu held.
func (l *Log) prune(at time.Time, retentionDays int) error {
	if retentionDays <= 0 { // as for the history
		retentionDays = store.Empty().Settings.RetentionDays
	}
	y, m, d := at.In(l.location).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, l.location)
	key := day.Format(time.DateOnly) + "/" + strconv.Itoa(retentionDays)
	if l.pruned == key {
		return nil
	}
	entries, err := os.ReadDir(l.folder)
	if err != nil {
		return fmt.Errorf("clean up pacing log: %w", err)
	}
	oldest := day.AddDate(0, 0, -retentionDays)
	var failed []error
	for _, entry := range entries {
		name, isLog := strings.CutSuffix(entry.Name(), extension)
		month, err := time.ParseInLocation(monthName, name, l.location)
		if !isLog || err != nil || month.AddDate(0, 1, 0).After(oldest) {
			continue
		}
		if err := os.Remove(filepath.Join(l.folder, entry.Name())); err != nil {
			failed = append(failed, fmt.Errorf("clean up pacing log: %w", err))
		}
	}
	l.pruned = key
	return errors.Join(failed...)
}
