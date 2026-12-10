package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestD1T1S3_NoSecretReachesTheLog(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(NewHandler(&buf, slog.LevelDebug))
	secrets := map[string]string{
		"password": "hunter22", "token": "tok-123", "refresh_token": "rt_abcdef123456", "access_token": "1|abcdefghijklmnopqrstuvwxyz",
		"secret": "JBSWY3DPEHPK3PXP", "code": "123456", "recovery_code": "ABCD-EFGH", "otp": "998877",
		"private_key": "pk-material", "offline_grant": "eyJraWQiOiIyMDI2LTEyIn0.c2lnbmF0dXJlLXNpZ25hdHVyZQ", "Authorization": "Bearer xyz",
	}
	for k, v := range secrets {
		log.Info("login step", k, v)
	}
	log.Info("sent header Bearer abc.def.ghi and token rt_zzzzzz99999")
	log.Error("refresh failed", "err", errors.New("server said rt_leak123456 was reused"))
	log.With("access_token", "1|abcdefghijklmnopqrstuvwxyz").WithGroup("req").Info("call", "refresh_token", "rt_grouped0000")
	out := buf.String()
	for _, v := range []string{"hunter22", "tok-123", "rt_", "abcdefghijklmnopqrstuvwxyz", "JBSWY3DPEHPK3PXP", "123456", "ABCD-EFGH",
		"998877", "pk-material", "eyJraWQ", "Bearer xyz", "abc.def.ghi"} {
		if strings.Contains(out, v) {
			t.Errorf("secret %q reached the log:\n%s", v, out)
		}
	}
	if strings.Count(out, Redacted) < len(secrets) {
		t.Fatalf("expected redaction markers:\n%s", out)
	}
	// Ordinary values pass through.
	buf.Reset()
	log.Info("pull applied", "rows", 42, "resource_type", "players")
	if !strings.Contains(buf.String(), `"rows":42`) || !strings.Contains(buf.String(), "players") {
		t.Fatalf("ordinary attrs lost: %s", buf.String())
	}
}
