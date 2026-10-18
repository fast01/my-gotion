// Package logging configures one structured logger for the Go backend and the
// webview. It writes to stderr and to a rotating per-user file, never inside
// the synced workspace.
package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxMessage = 4000
	maxField   = 1000
	maxFields  = 20
)

const (
	fileName       = "mygotion.log"
	configFileName = "logging.json"
	defaultMaxSize = 10 << 20 // 10 MiB
	defaultBackups = 5
)

// Options configures Setup. Zero values are sensible defaults: text format,
// console mirroring, 10 MiB files and five backups.
type Options struct {
	Dir      string
	Console  bool
	Format   string
	MaxSize  int64
	MaxFiles int
}

type storedConfig struct {
	Level  string `json:"level"`
	Format string `json:"format,omitempty"`
}

var (
	levelVar = new(slog.LevelVar)

	mu           sync.Mutex
	closeFn      func() error
	activeDir    string
	activePath   string
	activeFormat string
)

// Setup installs the process-wide logger. It returns an error when the file
// sink cannot be opened, but still installs the console handler so startup
// failures remain visible.
func Setup(opts Options) error {
	dir := strings.TrimSpace(opts.Dir)
	if env := strings.TrimSpace(os.Getenv("MYGOTION_LOG_DIR")); env != "" {
		dir = env
	}

	saved := loadConfig(dir)
	levelName := firstNonEmpty(os.Getenv("MYGOTION_LOG_LEVEL"), saved.Level)
	level, ok := parseLevel(levelName)
	if !ok {
		level = slog.LevelInfo
	}
	levelVar.Set(level)

	format := normalizeFormat(firstNonEmpty(os.Getenv("MYGOTION_LOG_FORMAT"), opts.Format, saved.Format))
	maxSize := opts.MaxSize
	if maxSize <= 0 {
		maxSize = defaultMaxSize
	}
	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = defaultBackups
	}

	writers := make([]io.Writer, 0, 2)
	var file *rotatingFile
	var fileErr error
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fileErr = fmt.Errorf("failed to create log directory %s: %w", dir, err)
		} else if file, fileErr = newRotatingFile(filepath.Join(dir, fileName), maxSize, maxFiles); fileErr != nil {
			fileErr = fmt.Errorf("failed to open log file: %w", fileErr)
		} else {
			writers = append(writers, file)
		}
	}
	if consoleEnabled(opts.Console) {
		writers = append(writers, os.Stderr)
	}
	if len(writers) == 0 {
		writers = append(writers, os.Stderr)
	}

	var out io.Writer
	if len(writers) == 1 {
		out = writers[0]
	} else {
		out = io.MultiWriter(writers...)
	}
	handlerOpts := &slog.HandlerOptions{
		Level:       levelVar,
		ReplaceAttr: replaceAttr,
	}
	var handler slog.Handler
	if format == "json" {
		handler = slog.NewJSONHandler(out, handlerOpts)
	} else {
		handler = slog.NewTextHandler(out, handlerOpts)
	}

	var closeFile func() error
	if file != nil {
		closeFile = file.Close
	}
	mu.Lock()
	previous := closeFn
	closeFn = closeFile
	activeDir = dir
	activePath = ""
	if file != nil {
		activePath = file.Path()
	}
	activeFormat = format
	mu.Unlock()
	if previous != nil {
		_ = previous()
	}
	slog.SetDefault(slog.New(handler))

	return fileErr
}
func Close() error {
	mu.Lock()
	fn := closeFn
	closeFn = nil
	dir, format := activeDir, activeFormat
	mu.Unlock()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level:       levelVar,
		ReplaceAttr: replaceAttr,
	})))
	if format == "" || dir == "" {
		return nil
	}
	if fn == nil {
		return nil
	}
	return fn()
}

// Dir reports the directory holding the log file, or "" when file logging is
// disabled.
func Dir() string {
	mu.Lock()
	defer mu.Unlock()
	return activeDir
}

// Path reports the active log file, or "" when file logging is disabled.
func Path() string {
	mu.Lock()
	defer mu.Unlock()
	return activePath
}

// Format reports "text" or "json".
func Format() string {
	mu.Lock()
	defer mu.Unlock()
	if activeFormat == "" {
		return "text"
	}
	return activeFormat
}

// Level reports the current level in lowercase.
func Level() string {
	return strings.ToLower(levelVar.Level().String())
}

// Levels lists the accepted level names for UI controls.
func Levels() []string {
	return []string{"debug", "info", "warn", "error"}
}

// SetLevel changes the process-wide level and persists it next to the log
// file. An unknown name is rejected instead of silently falling back.
func SetLevel(name string) error {
	level, ok := parseLevel(name)
	if !ok {
		return fmt.Errorf("unknown log level %q", name)
	}
	levelVar.Set(level)

	mu.Lock()
	dir, format := activeDir, activeFormat
	mu.Unlock()
	if dir == "" {
		return nil
	}
	return writeConfig(dir, storedConfig{Level: strings.ToLower(strings.TrimSpace(name)), Format: format})
}

// Write records one webview-originated entry. Values are bounded and field
// names sorted so a broken page cannot flood or scramble the log.
func Write(levelName, component, message string, fields map[string]string) {
	level, ok := parseLevel(levelName)
	if !ok {
		level = slog.LevelInfo
	}
	if strings.TrimSpace(component) == "" {
		component = "ui"
	}
	if len(message) > maxMessage {
		message = message[:maxMessage] + "…"
	}

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) > maxFields {
		keys = keys[:maxFields]
	}
	args := make([]any, 0, len(keys)*2)
	for _, key := range keys {
		value := fields[key]
		if len(value) > maxField {
			value = value[:maxField] + "…"
		}
		args = append(args, key, value)
	}
	slog.Default().With("component", component).Log(context.Background(), level, message, args...)
}

// Component returns a logger tagged with component=<name>. It resolves the
// default handler on every call, so package-level values created before Setup
// still follow the configured sink.
func Component(name string) ComponentLogger {
	return ComponentLogger{name: name}
}

type ComponentLogger struct {
	name string
}

func (l ComponentLogger) Debug(msg string, args ...any) {
	l.emit(slog.LevelDebug, msg, args...)
}

func (l ComponentLogger) Info(msg string, args ...any) {
	l.emit(slog.LevelInfo, msg, args...)
}

func (l ComponentLogger) Warn(msg string, args ...any) {
	l.emit(slog.LevelWarn, msg, args...)
}

func (l ComponentLogger) Error(msg string, args ...any) {
	l.emit(slog.LevelError, msg, args...)
}

func (l ComponentLogger) emit(level slog.Level, msg string, args ...any) {
	logger := slog.Default().With("component", l.name)
	if _, file, line, ok := runtime.Caller(2); ok {
		logger = logger.With("caller", filepath.Base(file)+":"+strconv.Itoa(line))
	}
	logger.Log(context.Background(), level, msg, args...)
}

// SafeURL strips credentials, query and fragment before a URL is written to a
// log line. Unparsable values are replaced instead of echoed.
func SafeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "<invalid-url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func replaceAttr(_ []string, a slog.Attr) slog.Attr {
	switch a.Key {
	case slog.TimeKey:
		if t, ok := a.Value.Any().(time.Time); ok {
			a.Value = slog.StringValue(t.Format("2006-01-02 15:04:05.000"))
		}
	case slog.LevelKey:
		if level, ok := a.Value.Any().(slog.Level); ok {
			a.Value = slog.StringValue(strings.ToLower(level.String()))
		}
	}
	return a
}

func parseLevel(name string) (slog.Level, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "info":
		return slog.LevelInfo, true
	case "debug":
		return slog.LevelDebug, true
	case "warn", "warning":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

func normalizeFormat(format string) string {
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		return "json"
	}
	return "text"
}

func consoleEnabled(option bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MYGOTION_LOG_CONSOLE"))) {
	case "0", "false", "off", "no":
		return false
	case "1", "true", "on", "yes":
		return true
	default:
		return option
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func configPath(dir string) string { return filepath.Join(dir, configFileName) }

func loadConfig(dir string) storedConfig {
	if dir == "" {
		return storedConfig{}
	}
	data, err := os.ReadFile(configPath(dir))
	if err != nil {
		return storedConfig{}
	}
	var cfg storedConfig
	if json.Unmarshal(data, &cfg) != nil {
		return storedConfig{}
	}
	return cfg
}

func writeConfig(dir string, cfg storedConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	target := configPath(dir)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
