// Package apperr defines the one error shape that crosses into the UI
// (Section 2.4): {code, message, details, retryable, needs_connection}.
// Messages are plain English; no stack trace or SQL text ever appears.
package apperr

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/upca/cricketsummary/internal/rules"
	"github.com/upca/cricketsummary/internal/store"
)

// Code is a BE error code or a local code.
type Code string

// BE codes (BE §10.1) and local codes (Section 2.4).
const (
	MalformedRequest       Code = "MALFORMED_REQUEST"
	Unauthenticated        Code = "UNAUTHENTICATED"
	InvalidCredentials     Code = "INVALID_CREDENTIALS"
	SessionRevoked         Code = "SESSION_REVOKED"
	RefreshReused          Code = "REFRESH_REUSED"
	Invalid2FACode         Code = "INVALID_2FA_CODE"
	Forbidden              Code = "FORBIDDEN"
	AccountDisabled        Code = "ACCOUNT_DISABLED"
	PasswordChangeRequired Code = "PASSWORD_CHANGE_REQUIRED"
	NotFound               Code = "NOT_FOUND"
	VersionConflict        Code = "VERSION_CONFLICT"
	IDConflict             Code = "ID_CONFLICT"
	ResourceInUse          Code = "RESOURCE_IN_USE"
	MatchLocked            Code = "MATCH_LOCKED"
	MatchFinalized         Code = "MATCH_FINALIZED"
	DeviceLimitReached     Code = "DEVICE_LIMIT_REACHED"
	CursorExpired          Code = "CURSOR_EXPIRED"
	ChallengeExpired       Code = "CHALLENGE_EXPIRED"
	SnapshotExpired        Code = "SNAPSHOT_EXPIRED"
	ValidationFailed       Code = "VALIDATION_FAILED"
	TeamFull               Code = "TEAM_FULL"
	SquadFull              Code = "SQUAD_FULL"
	TooManyBowlingTypes    Code = "TOO_MANY_BOWLING_TYPES"
	MatchNotConsistent     Code = "MATCH_NOT_CONSISTENT"
	DismissalRule          Code = "DISMISSAL_RULE"
	NotInSquad             Code = "NOT_IN_SQUAD"
	ClientUpgradeRequired  Code = "CLIENT_UPGRADE_REQUIRED"
	RateLimited            Code = "RATE_LIMITED"
	FeatureDisabled        Code = "FEATURE_DISABLED"

	LocalValidation          Code = "LOCAL_VALIDATION"
	NeedsConnection          Code = "NEEDS_CONNECTION"
	NotReady                 Code = "NOT_READY"
	ReadOnly                 Code = "READ_ONLY"
	DBBusy                   Code = "DB_BUSY"
	DBCorrupt                Code = "DB_CORRUPT"
	DBConfigInvalid          Code = "DB_CONFIG_INVALID"
	DBFull                   Code = "DB_FULL"
	SecureStorageUnavailable Code = "SECURE_STORAGE_UNAVAILABLE"
	OfflineGrantExpired      Code = "OFFLINE_GRANT_EXPIRED"
	ClockRollback            Code = "CLOCK_ROLLBACK"
	TOTPRequired             Code = "TOTP_REQUIRED"
	ReviewRequired           Code = "REVIEW_REQUIRED"
	Internal                 Code = "INTERNAL"
)

// Messages is the plain-English message for every code (D15.T1.S2 audits it).
var Messages = map[Code]string{
	MalformedRequest:         "The request was not understood.",
	Unauthenticated:          "Please sign in again.",
	InvalidCredentials:       "The phone number, username or password is not correct.",
	SessionRevoked:           "This device was signed out. Please sign in again.",
	RefreshReused:            "This device was signed out for safety. Please sign in again.",
	Invalid2FACode:           "That code is not correct. Try the newest code from your authenticator app.",
	Forbidden:                "You do not have permission to do this.",
	AccountDisabled:          "This account has been disabled. Contact your administrator.",
	PasswordChangeRequired:   "You need to change your password before continuing.",
	NotFound:                 "That record could not be found.",
	VersionConflict:          "Someone else changed this record. Review the latest version and try again.",
	IDConflict:               "A different record already uses this id.",
	ResourceInUse:            "This record is used by a match and cannot be deleted.",
	MatchLocked:              "Another device is scoring this match.",
	MatchFinalized:           "This match is finalized.",
	DeviceLimitReached:       "This account is signed in on too many devices. Remove one to continue.",
	CursorExpired:            "This device has been offline too long and needs a full refresh.",
	ChallengeExpired:         "The sign-in step expired. Please start again.",
	SnapshotExpired:          "The download expired and will restart.",
	ValidationFailed:         "Some values are not valid.",
	TeamFull:                 "A team can have at most 20 players.",
	SquadFull:                "A match squad can have at most 20 players.",
	TooManyBowlingTypes:      "A player can have at most two bowling types.",
	MatchNotConsistent:       "The scorecard does not add up yet.",
	DismissalRule:            "The dismissal details do not match how the batter was out.",
	NotInSquad:               "That player is not in the match squad.",
	ClientUpgradeRequired:    "A newer version of the app is required to sync.",
	RateLimited:              "Too many attempts. Please wait and try again.",
	FeatureDisabled:          "This is not available yet. Ask your administrator.",
	LocalValidation:          "Some values are not valid.",
	NeedsConnection:          "Needs a connection.",
	NotReady:                 "The first download from the server has not finished yet.",
	ReadOnly:                 "This record cannot be changed here.",
	DBBusy:                   "The app is busy. Please try again.",
	DBCorrupt:                "The local data file is damaged. Open recovery to continue.",
	DBConfigInvalid:          "The local data file cannot be used safely. Open recovery to continue.",
	DBFull:                   "The disk is full. Free some space and try again.",
	SecureStorageUnavailable: "Windows secure storage is not available.",
	OfflineGrantExpired:      "Connect to the internet to continue.",
	ClockRollback:            "The computer's clock was moved back. Connect to the internet to continue.",
	TOTPRequired:             "Enter the code from your authenticator app.",
	ReviewRequired:           "Your changes will be sent to the Super Admin for review. Confirm to continue.",
	Internal:                 "Something went wrong. Please try again.",
}

// Error is the AppError DTO. It is also a Go error.
type Error struct {
	Code            Code                `json:"code"`
	Message         string              `json:"message"`
	Details         map[string][]string `json:"details,omitempty"`
	Retryable       bool                `json:"retryable"`
	NeedsConnection bool                `json:"needs_connection"`
	Extra           map[string]any      `json:"extra,omitempty"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

// New returns an Error with the standard message for code.
func New(code Code) *Error {
	return &Error{Code: code, Message: Messages[code], Retryable: code == DBBusy, NeedsConnection: code == NeedsConnection}
}

// WithMessage returns an Error with a custom plain-English message.
func WithMessage(code Code, format string, args ...any) *Error {
	e := New(code)
	e.Message = fmt.Sprintf(format, args...)
	return e
}

// WithDetails returns an Error carrying per-field messages.
func WithDetails(code Code, details map[string][]string) *Error {
	e := New(code)
	e.Details = details
	return e
}

// From converts any error into an *Error. Unknown errors become INTERNAL and
// are logged (with redaction) so the UI never sees Go or SQL text.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	var re *rules.Error
	if errors.As(err, &re) {
		code := Code(re.Code)
		if code == ValidationFailed {
			code = LocalValidation
		}
		return WithDetails(code, re.Details)
	}
	switch {
	case errors.Is(err, store.ErrNewerSchema):
		return WithMessage(ReadOnly, "This data was saved by a newer version of the app.")
	case errors.Is(err, store.ErrConfigInvalid):
		return New(DBConfigInvalid)
	case errors.Is(err, store.ErrReadOnly):
		return New(ReadOnly)
	case errors.Is(err, context.Canceled):
		return WithMessage(Internal, "The operation was cancelled.")
	}
	switch store.KindOf(err) {
	case store.KindBusy:
		return New(DBBusy)
	case store.KindCorrupt:
		return New(DBCorrupt)
	case store.KindFull:
		return New(DBFull)
	case store.KindIO, store.KindReadOnly:
		return WithMessage(Internal, "The local data file could not be written. Check the disk and try again.")
	}
	slog.Error("internal error", "err", err)
	return New(Internal)
}
