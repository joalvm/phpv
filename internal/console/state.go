package console

// State is the word that says how a thing ended or stands, with its tone.
// The states are a closed set, the one of the table "States" of
// docs/specs/terminal.md: a command names one and never gives a word or a
// tone of its own. The zero State is no state.
type State struct {
	name string
	tone Tone
}

// Key returns the key, in the translation files, of the word of the state.
func (s State) Key() string {
	if s.name == "" {
		return ""
	}

	return "console.state_" + s.name
}

// codes returns the SGR codes of the word of the state: its tone, and bold
// when the word is what the user looks for in the line. A state in the accent
// or the faint tone asks for nothing, so it is not bold.
func (s State) codes() string {
	if s.tone == ToneAccent || s.tone == ToneFaint {
		return toneCodes(s.tone)
	}

	return "1;" + toneCodes(s.tone)
}

// Active is the PHP that a terminal runs, or an extension that is on.
func Active() State { return State{name: "active", tone: ToneGood} }

// ActiveAll is every extension that the project asks for, on: the word of
// Active in the plural of Spanish, which counts them.
func ActiveAll() State { return State{name: "active_all", tone: ToneGood} }

// Done is a step that ended.
func Done() State { return State{name: "done", tone: ToneGood} }

// Inherits is a layer that gives way to the one below.
func Inherits() State { return State{name: "inherits", tone: ToneGood} }

// Meets is a PHP that the project admits.
func Meets() State { return State{name: "meets", tone: ToneGood} }

// OK is a check that found nothing wrong.
func OK() State { return State{name: "ok", tone: ToneGood} }

// TurnedOff is an extension that the command turned off.
func TurnedOff() State { return State{name: "turned_off", tone: ToneGood} }

// TurnedOn is an extension that the command turned on.
func TurnedOn() State { return State{name: "turned_on", tone: ToneGood} }

// UpToDate is a thing with nothing newer.
func UpToDate() State { return State{name: "up_to_date", tone: ToneGood} }

// Updated is a version that the command moved to a newer patch.
func Updated() State { return State{name: "updated", tone: ToneGood} }

// Installed is a version that is on this machine, in the accent tone.
func Installed() State { return State{name: "installed", tone: ToneAccent} }

// InstalledBehind is a version that is on this machine and has a newer
// patch: the word of Installed in the warning tone.
func InstalledBehind() State { return State{name: "installed", tone: ToneWarning} }

// Kept is a thing that something outside phpv, like an open program, did
// not let change.
func Kept() State { return State{name: "kept", tone: ToneWarning} }

// DoesNotLoad is an extension that PHP starts without.
func DoesNotLoad() State { return State{name: "does_not_load", tone: ToneBad} }

// DoesNotMeet is a PHP that the project does not admit.
func DoesNotMeet() State { return State{name: "does_not_meet", tone: ToneBad} }

// Failed is a step that an error stopped.
func Failed() State { return State{name: "failed", tone: ToneBad} }

// None is the lack of an active PHP.
func None() State { return State{name: "none", tone: ToneBad} }

// NotWritten is a file that stayed as it was.
func NotWritten() State { return State{name: "not_written", tone: ToneBad} }

// Problem is a check that found something to fix.
func Problem() State { return State{name: "problem", tone: ToneBad} }

// AlreadyActive is an extension that was on before the command that turns it
// on.
func AlreadyActive() State { return State{name: "already_active", tone: ToneFaint} }

// AlreadySo is a thing that was as the command leaves it.
func AlreadySo() State { return State{name: "already_so", tone: ToneFaint} }

// Skipped is a check that does not apply here.
func Skipped() State { return State{name: "skipped", tone: ToneFaint} }

// Paint returns word, the text of the state in the user's language, in the
// tone of the state, for a table whose cells are not leader lines. The caller
// decides whether color is on.
func (s State) Paint(word string) string {
	if word == "" {
		return word
	}

	return sgr(s.codes()) + word + sgrReset
}
