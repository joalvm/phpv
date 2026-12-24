package doctor

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
)

// Status is what a check found.
type Status string

// The statuses of a check, as the document of phpv doctor names them.
const (
	// StatusOK is a check that found nothing wrong.
	StatusOK Status = "ok"

	// StatusProblem is a check that found a problem, or that could not run.
	StatusProblem Status = "problem"

	// StatusSkipped is a check that does not apply to this machine.
	StatusSkipped Status = "skipped"
)

// Text is a text of the translation files and its arguments, so the
// command words it in the user's language, and in English for --json.
type Text struct {
	// Key is the key of the text, like doctor.php_in_path_ok.
	Key  string
	Args []any

	// Counted makes the text one that counts Count things, as a terminal
	// words it: with Key as the name of the count, the text of Key_one for
	// one and the text of Key_many for any other number. A language that
	// counts in another way brings its own rule to the translator.
	Counted bool
	Count   int
}

// Result is what one check found.
type Result struct {
	// ID is the stable name of the check, like php_in_path.
	ID     string
	Status Status

	// Message says what the check found, or why it was skipped.
	Message Text

	// Hint says how to fix a problem. It is empty for any other status.
	Hint Text

	// Items are what a problem is about, like paths, in the order the
	// message names them. They are empty for any other status.
	Items []string

	// Err is the error of a check that could not run. Its message and its hint
	// are the ones of the error, as phpv prints it, and Message and Hint are
	// empty.
	Err error

	// Datum is the short text that stands for the result on its line of a
	// terminal: what the check found, in at most 30 characters, its own paths
	// and numbers aside. The document does not have it.
	Datum Text

	// Title names a problem in a few words, for a terminal. The document does
	// not have it.
	Title Text

	// Found says what a problem found, for a terminal, which shows it below
	// Title: it adds to the title and does not repeat it, as Message does.
	Found Text

	// Steps say what to do, one for each line of a terminal, when Hint alone
	// does not fit there.
	Steps []Text

	// Short is the datum that a terminal shows when its line has no room for
	// Datum: the same thing, counted. It is empty when Datum always fits.
	Short Text

	// Ways say what to do about a problem on the screen where the tabs of
	// phpv fix it, in place of Steps and Hint, which name a command. They
	// follow one another on one line, a sentence each. They are empty for a
	// problem that a command fixes there too.
	Ways []Text
}

// Report is what phpv doctor found: the result of every check, in order.
type Report struct {
	Checks []Result
}

// Problems counts the checks that found a problem.
func (r Report) Problems() int {
	problems := 0

	for _, check := range r.Checks {
		if check.Status == StatusProblem {
			problems++
		}
	}

	return problems
}

// say returns the text doctor.<name> with its arguments.
func say(name string, args ...any) Text {
	return Text{Key: "doctor." + name, Args: args}
}

// counted returns the text doctor.<name> that counts n, with its arguments.
func counted(name string, n int, args ...any) Text {
	return Text{Key: "doctor." + name, Args: args, Counted: true, Count: n}
}

// pass returns the result of a check that found nothing wrong. Its datum is
// the text of the message with the ending _datum.
func pass(id string, message Text) Result {
	return Result{ID: id, Status: StatusOK, Message: message, Datum: sibling(message, "_datum")}
}

// skip returns the result of a check that does not apply, with the reason.
// Its datum is the text of the reason with the ending _datum, as a pass has.
func skip(id string, reason Text) Result {
	return Result{ID: id, Status: StatusSkipped, Message: reason, Datum: sibling(reason, "_datum")}
}

// problem returns the result of a check that found a problem: its message,
// the hint that says how to fix it, and the items it is about. Its title,
// what it found and its datum are the texts of the message with the endings
// _title, _found and _datum, and the second one takes the arguments of the
// message.
func problem(id string, message, hint Text, items []string) Result {
	return Result{
		ID: id, Status: StatusProblem, Message: message, Hint: hint, Items: items,
		Title: sibling(message, "_title"), Datum: sibling(message, "_datum"),
		Found: Text{Key: message.Key + "_found", Args: message.Args},
	}
}

// failed returns the result of a check that could not run, because err
// stopped it.
func failed(id string, err error) Result {
	return Result{ID: id, Status: StatusProblem, Err: err, Datum: say("could_not_check")}
}

// withDatum returns r with datum in place of its own.
func (r Result) withDatum(datum Text) Result {
	r.Datum = datum

	return r
}

// adding returns r with sentence after its message and after what it found.
func (r Result) adding(sentence Text) Result {
	r.Message = say("sentences", r.Message, sentence)
	r.Found = say("sentences", r.Found, sentence)

	return r
}

// naming returns r with the datum that names the extensions of names, sorted,
// like gd, intl and redis are missing, and the count that takes its place when
// the names do not fit the column of the datum.
func (r Result) naming(names []string) Result {
	sorted := console.Names(slices.Sorted(slices.Values(names)))

	r.Datum = counted("project_extensions_names", len(names), sorted)
	r.Short = counted("project_extensions_count", len(names), len(names))

	return r
}

// withWays returns r with the ways that the screen shows in place of its
// steps and its hint.
func (r Result) withWays(ways ...Text) Result {
	r.Ways = ways

	return r
}

// withSteps returns r with the steps that a terminal shows in place of its
// hint.
func (r Result) withSteps(steps ...Text) Result {
	r.Steps = steps

	return r
}
