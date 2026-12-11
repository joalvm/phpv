package doctor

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

// pass returns the result of a check that found nothing wrong.
func pass(id string, message Text) Result {
	return Result{ID: id, Status: StatusOK, Message: message}
}

// skip returns the result of a check that does not apply, with the reason.
func skip(id string, reason Text) Result {
	return Result{ID: id, Status: StatusSkipped, Message: reason}
}

// problem returns the result of a check that found a problem: its message,
// the hint that says how to fix it, and the items it is about.
func problem(id string, message, hint Text, items []string) Result {
	return Result{ID: id, Status: StatusProblem, Message: message, Hint: hint, Items: items}
}

// failed returns the result of a check that could not run, because err
// stopped it.
func failed(id string, err error) Result {
	return Result{ID: id, Status: StatusProblem, Err: err}
}
