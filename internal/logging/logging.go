// Package logging sets up slog JSON logs with rotation and a redacting
// handler. No secret may reach a log: sensitive keys and secret-looking
// values are replaced with [REDACTED] before formatting.
package logging

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// Redacted replaces every sensitive value.
const Redacted = "[REDACTED]"

var sensitiveKeys = map[string]bool{
	"password": true, "current_password": true, "new_password": true, "new_password_confirmation": true,
	"token": true, "refresh_token": true, "access_token": true, "challenge_token": true,
	"secret": true, "sealed_secret": true, "code": true, "recovery_code": true, "recovery_codes": true,
	"otp": true, "private_key": true, "offline_grant": true, "grant": true, "authorization": true,
}

// Secret-looking values: refresh tokens, bearer headers, Sanctum tokens
// ("12|abc…"), and compact grants (base64url JSON "eyJ…" + "." + signature).
var sensitiveValue = regexp.MustCompile(`(?i)(rt_[A-Za-z0-9_\-]+|bearer\s+\S+|\b\d+\|[A-Za-z0-9]{20,}|eyJ[A-Za-z0-9_\-]{10,}\.[A-Za-z0-9_\-]{10,})`)

// IsSensitiveKey reports whether a log or DTO key must never carry a value.
func IsSensitiveKey(k string) bool {
	k = strings.ToLower(k)
	return sensitiveKeys[k] || strings.HasSuffix(k, "_token") || strings.HasSuffix(k, "_secret") || strings.HasSuffix(k, "password")
}

// RedactString masks secret-looking substrings.
func RedactString(s string) string { return sensitiveValue.ReplaceAllString(s, Redacted) }

func replaceAttr(_ []string, a slog.Attr) slog.Attr {
	if IsSensitiveKey(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	switch a.Value.Kind() {
	case slog.KindString:
		if s := a.Value.String(); sensitiveValue.MatchString(s) {
			return slog.String(a.Key, RedactString(s))
		}
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok {
			return slog.String(a.Key, RedactString(err.Error()))
		}
	}
	return a
}

// redactingHandler also redacts the record message, which ReplaceAttr does not see.
type redactingHandler struct{ slog.Handler }

func (h redactingHandler) Handle(ctx context.Context, r slog.Record) error {
	if sensitiveValue.MatchString(r.Message) {
		nr := slog.NewRecord(r.Time, r.Level, RedactString(r.Message), r.PC)
		r.Attrs(func(a slog.Attr) bool { nr.AddAttrs(a); return true })
		r = nr
	}
	return h.Handler.Handle(ctx, r)
}

func (h redactingHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return redactingHandler{h.Handler.WithAttrs(as)}
}

func (h redactingHandler) WithGroup(n string) slog.Handler {
	return redactingHandler{h.Handler.WithGroup(n)}
}

// NewHandler returns a redacting JSON handler writing to w.
func NewHandler(w io.Writer, level slog.Leveler) slog.Handler {
	return redactingHandler{slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level, ReplaceAttr: replaceAttr})}
}

// Setup creates the rotating file logger (10 MB × 10) in dir and a second
// logger for Wails' own messages on the same file at WARN: Wails logs every
// binding call's arguments and results at DEBUG, positionally, where key
// redaction cannot see a password. Close the closer at shutdown to flush.
func Setup(dir string, level slog.Leveler) (app *slog.Logger, framework *slog.Logger, closer io.Closer) {
	rot := &lumberjack.Logger{
		Filename:   filepath.Join(dir, "upca.log"),
		MaxSize:    10, // MB
		MaxBackups: 10,
		LocalTime:  false,
		Compress:   false,
	}
	return slog.New(NewHandler(rot, level)), slog.New(NewHandler(rot, slog.LevelWarn)), rot
}
