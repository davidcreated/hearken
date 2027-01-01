// Package session holds the rules of a listening session: greet, open the
// microphone, play the chime only once it is really open, wait briefly for
// a command said in the same breath as the wake phrase, retry after
// silence and errors, fall back to the other recogniser, and close after
// the reply.
//
// The rules are a state machine whose effects are data. A caller feeds it
// events (the greeting finished, the recogniser is listening, words were
// heard, a timer fired) and carries out the effects it returns (speak this,
// start the recogniser, play the chime, wait 300 ms). There are no
// goroutines or clocks inside, so every rule can be checked with a table.
package session

import "time"

// Timings the rules use.
const (
	WakeCommandWindow = 700 * time.Millisecond
	SilenceRestart    = 300 * time.Millisecond
	MaximumRestart    = 8 * time.Second
	ReplyLingers      = 2500 * time.Millisecond
)

// ErrorBackoff is how long to wait before each retry after an error; the
// last value repeats.
var ErrorBackoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}

// ToneHintCommands is how many commands a person gives before the "speak
// after the tone" hint stops showing.
const ToneHintCommands = 3

// ShowToneHint reports whether to show the "speak after the tone" hint to
// someone who has given commandsHeard commands. The caller keeps the count.
func ShowToneHint(commandsHeard int) bool { return commandsHeard < ToneHintCommands }

// Route is a way to recognise speech. A session tries the route it starts
// on and, if that recogniser is unavailable, the other one once.
type Route string

const (
	Online   Route = "online"
	OnDevice Route = "on-device"
)

func (r Route) other() Route {
	if r == OnDevice {
		return Online
	}
	return OnDevice
}

// Config is what the session says by itself.
type Config struct {
	// Greeting asks for a command, such as "What would you like?".
	Greeting string
	// CannotListen is the reply when neither route can recognise speech.
	CannotListen string
}

// Phase is how far the microphone has got.
type Phase string

const (
	// GettingReady: the greeting is playing or the recogniser is starting.
	// Anything said now is lost, so the screen says "Getting ready".
	GettingReady Phase = "getting-ready"
	// Open: the recogniser is listening.
	Open Phase = "open"
)

// State is Idle, Listening, Working or Replied.
type State interface{ state() }

// Idle: no session.
type Idle struct{}

// Listening: the session is waiting for words.
type Listening struct {
	Phase Phase
	// Spoken is what the session is saying while getting ready.
	Spoken string
	// Heard is what the recogniser has caught so far.
	Heard string
	// Retrying is true once the session has restarted the recogniser.
	Retrying bool
}

// Working: the caller is carrying out Heard.
type Working struct{ Heard string }

// Replied: the session is saying Message and will close or listen again.
type Replied struct{ Heard, Message string }

func (Idle) state()      {}
func (Listening) state() {}
func (Working) state()   {}
func (Replied) state()   {}

// Event is something that happened.
type Event interface{ event() }

// Start opens a session. Woken means the wake phrase started it: there is
// no greeting, and the session waits WakeCommandWindow for a command said
// in the same breath before asking.
type Start struct {
	Woken bool
	Route Route
}

// SpeechFinished: the text from the last Speak effect has been said (or
// failed to play).
type SpeechFinished struct{}

// RecognizerListening: the recogniser reports that the microphone is open.
type RecognizerListening struct{}

// Result: the recogniser heard Words; Final means it has finished.
type Result struct {
	Words string
	Final bool
}

// RecognizerDone: the recogniser stopped listening.
type RecognizerDone struct{}

// Failed: the recogniser reported an error. Permanent errors wait the
// longest before a retry.
type Failed struct {
	Kind      FailureKind
	Permanent bool
}

// TimerFired: the timer from an After effect ran out.
type TimerFired struct{ Timer Timer }

// Then is what happens after a reply is said.
type Then string

const (
	// Close after ReplyLingers.
	Close Then = "close"
	// KeepListening asks a follow-up question and listens for the answer.
	KeepListening Then = "keep-listening"
	// KeepOpen leaves the reply on screen until the user acts.
	KeepOpen Then = "keep-open"
)

// Reply: the caller's answer to Handle (or anything else it wants to say).
// Say is what to speak when it differs from Message, such as a short "OK"
// for a switch that worked.
type Reply struct {
	Message string
	Say     string
	Then    Then
}

// Cancel: the user closed the session.
type Cancel struct{}

func (Start) event()               {}
func (SpeechFinished) event()      {}
func (RecognizerListening) event() {}
func (Result) event()              {}
func (RecognizerDone) event()      {}
func (Failed) event()              {}
func (TimerFired) event()          {}
func (Reply) event()               {}
func (Cancel) event()              {}

// Effect is something for the caller to do.
type Effect interface{ effect() }

// Prepare warms up the speaker, the recogniser and the chime while the
// greeting plays.
type Prepare struct{}

// Speak says Text, then the caller sends SpeechFinished.
type Speak struct{ Text string }

// StopSpeaking cuts off whatever is being said.
type StopSpeaking struct{}

// StartRecognizer starts listening on Route.
type StartRecognizer struct{ Route Route }

// CancelRecognizer stops the recogniser without a result.
type CancelRecognizer struct{}

// PlayChime plays the tone that means "speak now".
type PlayChime struct{}

// Haptic gives the tap that goes with the chime.
type Haptic struct{}

// After asks for TimerFired{Timer} once Delay has passed. A timer the
// session no longer wants is ignored when it fires, so there is nothing to
// cancel.
type After struct {
	Delay time.Duration
	Timer Timer
}

// Handle carries out Text, then the caller sends a Reply.
type Handle struct{ Text string }

// Release ends the session: let go of the recogniser and resume listening
// for the wake phrase.
type Release struct{}

func (Prepare) effect()          {}
func (Speak) effect()            {}
func (StopSpeaking) effect()     {}
func (StartRecognizer) effect()  {}
func (CancelRecognizer) effect() {}
func (PlayChime) effect()        {}
func (Haptic) effect()           {}
func (After) effect()            {}
func (Handle) effect()           {}
func (Release) effect()          {}

// TimerKind says what a timer is for.
type TimerKind string

const (
	// WakeWindow: time to say a command after the wake phrase.
	WakeWindow TimerKind = "wake"
	// Restart: time before the recogniser starts again.
	Restart TimerKind = "restart"
	// Linger: time the reply stays before the session closes.
	Linger TimerKind = "linger"
)

// Timer names one After request. Pass it back unchanged in TimerFired.
type Timer struct {
	Kind TimerKind
	seq  int
}
