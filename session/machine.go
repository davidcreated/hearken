package session

import (
	"strings"
	"time"
)

// Machine runs one listening session at a time. It is not safe for
// concurrent use; feed it events from one place.
type Machine struct {
	cfg   Config
	state State
	route Route
	tried map[Route]bool
	// cued is true once this question's chime has played.
	cued bool
	// awaitingWake is true from a wake-phrase start until words arrive.
	awaitingWake bool
	// speaking is true while the session waits for its own speech to end
	// before starting the recogniser.
	speaking bool
	retried  bool
	retries  int
	then     Then
	seq      int
	wanted   map[TimerKind]int
}

// New returns an idle machine.
func New(cfg Config) *Machine {
	return &Machine{cfg: cfg, state: Idle{}, wanted: map[TimerKind]int{}}
}

// State is where the session is now.
func (m *Machine) State() State { return m.state }

// Step applies an event and returns the effects to carry out, in order.
// Events that don't apply to the current state are ignored.
func (m *Machine) Step(e Event) []Effect {
	switch e := e.(type) {
	case Start:
		return m.start(e)
	case SpeechFinished:
		return m.speechFinished()
	case RecognizerListening:
		return m.recognizerListening()
	case Result:
		return m.result(e)
	case RecognizerDone:
		return m.recognizerDone()
	case Failed:
		return m.failed(e)
	case TimerFired:
		return m.timerFired(e.Timer)
	case Reply:
		return m.reply(e)
	case Cancel:
		return m.cancel()
	}
	return nil
}

func (m *Machine) start(e Start) []Effect {
	switch m.state.(type) {
	case Listening, Working:
		return nil
	}
	effects := []Effect{Prepare{}}
	if _, replying := m.state.(Replied); replying {
		effects = append(effects, StopSpeaking{})
	}
	m.wanted = map[TimerKind]int{}
	m.route = e.Route
	if m.route == "" {
		m.route = Online
	}
	m.tried = map[Route]bool{}
	m.cued, m.retried, m.retries = false, false, 0
	m.awaitingWake = e.Woken
	if e.Woken {
		m.state = Listening{Phase: GettingReady}
		return append(effects, m.startRecognizer()...)
	}
	return append(effects, m.greetThenListen()...)
}

// greetThenListen asks for a command, then listens. A new question gets
// its own chime, so "speak after the tone" holds after a prompt too.
func (m *Machine) greetThenListen() []Effect {
	m.cued = false
	m.state = Listening{Phase: GettingReady, Spoken: m.cfg.Greeting}
	if m.cfg.Greeting == "" {
		return m.startRecognizer()
	}
	m.speaking = true
	return []Effect{Speak{Text: m.cfg.Greeting}}
}

func (m *Machine) startRecognizer() []Effect {
	l, ok := m.state.(Listening)
	if !ok {
		return nil
	}
	delete(m.wanted, Restart)
	m.speaking = false
	m.state = Listening{Phase: GettingReady, Spoken: l.Spoken, Retrying: m.retried}
	m.tried[m.route] = true
	return []Effect{StartRecognizer{Route: m.route}}
}

func (m *Machine) speechFinished() []Effect {
	switch m.state.(type) {
	case Listening:
		if m.speaking {
			return m.startRecognizer()
		}
	case Replied:
		switch m.then {
		case KeepOpen:
			return nil
		case KeepListening:
			m.retried = true
			m.cued = false
			m.state = Listening{Phase: GettingReady}
			return m.startRecognizer()
		}
		return []Effect{m.after(Linger, ReplyLingers)}
	}
	return nil
}

// recognizerListening opens the microphone. The chime plays here and not
// before: played first, people spoke over a microphone that wasn't open.
func (m *Machine) recognizerListening() []Effect {
	l, ok := m.state.(Listening)
	if !ok || m.speaking {
		return nil
	}
	l.Phase = Open
	m.state = l
	m.retries = 0
	if m.cued {
		return nil
	}
	m.cued = true
	effects := []Effect{Haptic{}, PlayChime{}}
	if m.awaitingWake {
		effects = append(effects, m.after(WakeWindow, WakeCommandWindow))
	}
	return effects
}

func (m *Machine) result(e Result) []Effect {
	l, ok := m.state.(Listening)
	if !ok || m.speaking {
		return nil
	}
	if strings.TrimSpace(e.Words) != "" {
		m.awaitingWake = false
	}
	l.Heard, l.Phase = e.Words, Open
	m.state = l
	if !e.Final {
		return nil
	}
	return m.finish(l.Heard)
}

func (m *Machine) recognizerDone() []Effect {
	l, ok := m.state.(Listening)
	if !ok || m.speaking {
		return nil
	}
	return m.finish(l.Heard)
}

func (m *Machine) finish(heard string) []Effect {
	if strings.TrimSpace(heard) == "" {
		if effects, ok := m.promptAfterSilentWake(); ok {
			return effects
		}
		return m.scheduleRestart(false, true)
	}
	delete(m.wanted, WakeWindow)
	delete(m.wanted, Restart)
	m.state = Working{Heard: heard}
	return []Effect{Handle{Text: heard}}
}

// promptAfterSilentWake asks "what would you like?" when the wake phrase
// came with no command after it.
func (m *Machine) promptAfterSilentWake() ([]Effect, bool) {
	if _, ok := m.state.(Listening); !ok || !m.awaitingWake {
		return nil, false
	}
	m.awaitingWake = false
	delete(m.wanted, WakeWindow)
	delete(m.wanted, Restart)
	return append([]Effect{CancelRecognizer{}}, m.greetThenListen()...), true
}

func (m *Machine) scheduleRestart(permanent, afterSilence bool) []Effect {
	l, ok := m.state.(Listening)
	if !ok {
		return nil
	}
	if _, pending := m.wanted[Restart]; pending && !permanent {
		return nil
	}
	m.retried = true
	m.state = Listening{Phase: GettingReady, Heard: l.Heard, Retrying: true}
	backoff := ErrorBackoff[min(m.retries, len(ErrorBackoff)-1)]
	m.retries++
	delay := backoff
	switch {
	case permanent:
		delay = MaximumRestart
	case afterSilence:
		delay = SilenceRestart
	}
	return []Effect{m.after(Restart, delay)}
}

func (m *Machine) failed(e Failed) []Effect {
	if _, ok := m.state.(Listening); !ok || m.speaking {
		return nil
	}
	switch e.Kind {
	case Unavailable:
		return m.tryOtherRoute()
	case HeardNothing:
		if effects, ok := m.promptAfterSilentWake(); ok {
			return effects
		}
	}
	return append([]Effect{CancelRecognizer{}}, m.scheduleRestart(e.Permanent, false)...)
}

// tryOtherRoute switches between online and on-device recognition once:
// online fails without internet and on-device fails where the phone has
// no model, so each is tried before giving up instead of retrying the same
// failure forever.
func (m *Machine) tryOtherRoute() []Effect {
	delete(m.wanted, Restart)
	effects := []Effect{CancelRecognizer{}}
	other := m.route.other()
	if m.tried[other] {
		return append(effects, m.reply(Reply{Message: m.cfg.CannotListen})...)
	}
	m.route = other
	return append(effects, m.after(Restart, SilenceRestart))
}

func (m *Machine) timerFired(t Timer) []Effect {
	if seq, ok := m.wanted[t.Kind]; !ok || seq != t.seq {
		return nil
	}
	delete(m.wanted, t.Kind)
	switch t.Kind {
	case WakeWindow:
		if l, ok := m.state.(Listening); ok && strings.TrimSpace(l.Heard) == "" {
			effects, _ := m.promptAfterSilentWake()
			return effects
		}
	case Restart:
		return m.startRecognizer()
	case Linger:
		if _, ok := m.state.(Replied); ok {
			m.wanted = map[TimerKind]int{}
			m.state = Idle{}
			return []Effect{Release{}}
		}
	}
	return nil
}

func (m *Machine) reply(r Reply) []Effect {
	var heard string
	switch s := m.state.(type) {
	case Listening:
		heard = s.Heard
	case Working:
		heard = s.Heard
	case Replied:
		heard = s.Heard
	}
	m.wanted = map[TimerKind]int{}
	m.speaking = false
	m.then = r.Then
	if m.then == "" {
		m.then = Close
	}
	m.state = Replied{Heard: heard, Message: r.Message}
	say := r.Say
	if say == "" {
		say = r.Message
	}
	if say == "" {
		return m.speechFinished()
	}
	return []Effect{Speak{Text: say}}
}

func (m *Machine) cancel() []Effect {
	if _, idle := m.state.(Idle); idle {
		return nil
	}
	m.wanted = map[TimerKind]int{}
	m.speaking = false
	m.state = Idle{}
	return []Effect{CancelRecognizer{}, StopSpeaking{}, Release{}}
}

func (m *Machine) after(kind TimerKind, delay time.Duration) Effect {
	m.seq++
	m.wanted[kind] = m.seq
	return After{Delay: delay, Timer: Timer{Kind: kind, seq: m.seq}}
}
