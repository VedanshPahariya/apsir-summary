package app

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/upca/cricketsummary/internal/apiclient"
	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/auth"
	"github.com/upca/cricketsummary/internal/platform"
)

// Login signs in online (desktop §3.3) and opens the user's data when the
// session is complete.
func (k *Kernel) Login(ctx context.Context, identifier, password string) (auth.LoginResult, error) {
	res, err := k.Auth.Login(ctx, identifier, password)
	if err != nil {
		return res, AuthError(err)
	}
	if res.Result == "ok" {
		if err := k.Advance(ctx, res.Outcome); err != nil {
			return res, err
		}
	}
	return res, nil
}

// SubmitTwoFactor finishes a 2FA login.
func (k *Kernel) SubmitTwoFactor(ctx context.Context, code, recoveryCode string) (string, error) {
	out, err := k.Auth.SubmitTwoFactor(ctx, code, recoveryCode)
	if err != nil {
		return "", AuthError(err)
	}
	return out.State, k.Advance(ctx, out)
}

// ProvisionTOTP stores the offline TOTP secret (a server-verified code),
// which also unlocks this launch.
func (k *Kernel) ProvisionTOTP(ctx context.Context, code string) error {
	if err := k.Auth.ProvisionTOTP(ctx, code); err != nil {
		return AuthError(err)
	}
	return k.Advance(ctx, k.readyOutcome())
}

// UnlockTOTP checks the authenticator code on this device.
func (k *Kernel) UnlockTOTP(ctx context.Context, code string) error {
	if k.AuthState().State != StateTOTPRequired {
		return apperr.WithMessage(apperr.NotReady, "No unlock is waiting.")
	}
	if err := k.Auth.UnlockTOTP(code); err != nil {
		return AuthError(err)
	}
	return k.Advance(ctx, k.readyOutcome())
}

func (k *Kernel) readyOutcome() auth.Outcome {
	st := auth.StateReadyOffline
	if k.Auth.Online() {
		st = auth.StateReady
	}
	return auth.Outcome{State: st, UserID: k.Auth.UserID(), Online: k.Auth.Online()}
}

// ChangePassword changes the password; required first when the server says so.
func (k *Kernel) ChangePassword(ctx context.Context, current, next, confirmation string) error {
	out, err := k.Auth.ChangePassword(ctx, current, next, confirmation)
	if err != nil {
		return AuthError(err)
	}
	if k.AuthState().State == StatePasswordChangeRequired {
		return k.Advance(ctx, out)
	}
	return nil
}

// Logout signs out on this device; the database stays.
func (k *Kernel) Logout(ctx context.Context) {
	k.CloseUser()
	k.Auth.Logout(ctx)
	k.setAuth(AuthStateEvent{State: StateLoginRequired, Reason: "signed_out"})
}

// LogoutAll revokes every session of the user, then signs out here.
func (k *Kernel) LogoutAll(ctx context.Context, password string) error {
	if err := k.Auth.LogoutAll(ctx, password); err != nil {
		return AuthError(err)
	}
	k.CloseUser()
	k.setAuth(AuthStateEvent{State: StateLoginRequired, Reason: "signed_out"})
	return nil
}

// onSessionEnd handles a server-ended session (desktop §3.4) or a wipe.
func (k *Kernel) onSessionEnd(e auth.SessionEnd) {
	k.Log.Warn("session ended by the server", "reason", e.Code, "wipe", e.Wipe)
	k.CloseUser()
	reason := "session_revoked"
	msg := apperr.Messages[apperr.SessionRevoked]
	switch {
	case e.Wipe:
		k.finishWipe(context.Background(), e.UserID)
		reason, msg = "wiped", "This device was signed out and its data was removed by the administrator."
	case e.Code == "ACCOUNT_DISABLED":
		reason, msg = "account_disabled", apperr.Messages[apperr.AccountDisabled]
	case e.Code == "REFRESH_OUTCOME_UNKNOWN":
		reason, msg = "refresh_outcome_unknown", "Please sign in again. Your data on this computer is kept."
	case e.Code == "OFFLINE_EXPIRED":
		reason, msg = "offline_expired", "You have been offline for too long. Sign in again to continue. Your data on this computer is kept."
	}
	k.send(EvNotice, NoticeEvent{Level: "warning", Code: e.Code, Message: msg})
	k.setAuth(AuthStateEvent{State: StateLoginRequired, Reason: reason})
}

// finishWipe runs the resumable wipe procedure (desktop §3.8).
func (k *Kernel) finishWipe(ctx context.Context, userID string) {
	if err := k.Settings.Update(func(s *platform.GlobalSettings) { s.WipePending = userID }); err != nil {
		k.Log.Error("wipe marker not saved", "err", err)
	}
	k.CloseUser()
	if dir, err := k.Paths.UserDir(userID); err == nil {
		// The database is closed above; the whole folder (db, -wal, -shm,
		// backups) goes, as ordered by the Super Admin.
		if err := os.RemoveAll(dir); err != nil {
			k.Log.Error("wipe could not delete the data folder; will retry at next launch", "err", err)
			return
		}
	}
	k.Auth.Wipe(ctx, userID)
	if err := k.Settings.Update(func(s *platform.GlobalSettings) {
		if s.WipePending == userID {
			s.WipePending = ""
		}
	}); err != nil {
		k.Log.Error("wipe marker not cleared", "err", err)
	}
	k.Log.Warn("remote wipe completed")
}

// expireOffline signs out when the offline window closed while running.
func (k *Kernel) expireOffline() {
	k.CloseUser()
	k.Auth.ExpireOffline()
	k.send(EvNotice, NoticeEvent{Level: "warning", Code: "OFFLINE_EXPIRED",
		Message: "You have been offline for too long. Sign in again to continue. Your data on this computer is kept."})
	k.setAuth(AuthStateEvent{State: StateLoginRequired, Reason: "offline_expired"})
}

// authWorker ticks the clock high-water mark and closes the offline window.
func (k *Kernel) authWorker() Worker {
	return Worker{Name: "auth", Run: Every(time.Minute, func(ctx context.Context) error {
		k.Auth.TickClock()
		if !k.Auth.OfflineWindowOpen() {
			go k.expireOffline() // CloseUser stops this worker: never call it inline
		}
		return nil
	})}
}

// AuthError maps auth and API failures to AppErrors.
func AuthError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, auth.ErrTOTPWrong):
		return apperr.New(apperr.Invalid2FACode)
	case errors.Is(err, auth.ErrTOTPLocked):
		return apperr.WithMessage(apperr.RateLimited, "Too many wrong codes. Wait a moment and try again.")
	case errors.Is(err, auth.ErrNoTOTPSecret):
		return apperr.WithMessage(apperr.NeedsConnection, "Connect once to refresh your authenticator setup.")
	case errors.Is(err, auth.ErrNoChallenge):
		return apperr.New(apperr.ChallengeExpired)
	case errors.Is(err, auth.ErrLoginRequired), errors.Is(err, auth.ErrRefreshUnknown):
		return apperr.WithMessage(apperr.Unauthenticated, "Please sign in again.")
	case errors.Is(err, auth.ErrSecureStorage):
		return apperr.New(apperr.SecureStorageUnavailable)
	case errors.Is(err, auth.ErrGrantInvalid):
		return apperr.WithMessage(apperr.Internal, "The server's sign-in answer could not be verified.")
	}
	return APIError(err)
}

// APIError maps a server or transport failure to an AppError.
func APIError(err error) error {
	if err == nil {
		return nil
	}
	if apiclient.IsNetwork(err) {
		return apperr.WithMessage(apperr.NeedsConnection, "The server cannot be reached. Check the connection and try again.")
	}
	if ae := apiclient.AsAPI(err); ae != nil {
		code := apperr.Code(ae.Code)
		e := apperr.New(code)
		if e.Message == "" {
			e.Message = ae.Message
		}
		if (code == apperr.ValidationFailed || code == apperr.FeatureDisabled || e.Message == "") && ae.Message != "" {
			e.Message = ae.Message
		}
		if code == apperr.FeatureDisabled {
			e.Message = "This is not available yet. Ask your administrator."
		}
		if ae.Status == 429 && ae.RetryAfter > 0 {
			e.Message = "Too many attempts. Try again in " + ae.RetryAfter.Round(time.Second).String() + "."
		}
		e.Details = ae.Details
		if len(ae.Extra) > 0 {
			e.Extra = ae.Extra
		}
		e.NeedsConnection = false
		e.Retryable = ae.Status >= 500 || ae.Status == 429
		return e
	}
	return apperr.From(err)
}
