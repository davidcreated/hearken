package session

// FailureKind sorts recogniser errors by what to do about them.
type FailureKind string

const (
	// HeardNothing: silence or nothing recognisable. Listen again.
	HeardNothing FailureKind = "heard-nothing"
	// Busy: the recogniser was in use or cancelled. Back off and retry.
	Busy FailureKind = "busy"
	// Unavailable: this route can't recognise speech right now (no network
	// for an online recogniser, no model for an on-device one). Try the
	// other route.
	Unavailable FailureKind = "unavailable"
)

// Classify sorts the error codes the Android and iOS recognisers report,
// as the common speech plugins pass them on. Anything unknown counts as
// Unavailable, so the session tries the other route instead of retrying
// the same failure.
func Classify(code string) FailureKind {
	switch code {
	case "error_no_match", "error_speech_timeout":
		return HeardNothing
	case "error_busy", "error_client", "error_recognizer_busy",
		"error_request_cancelled", "error_speech_recognizer_already_active":
		return Busy
	}
	return Unavailable
}
