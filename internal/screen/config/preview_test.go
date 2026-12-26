package config

import (
	"testing"

	"github.com/joalvm/phpv/internal/phpini"
)

func TestPreview_AChangeOfEveryVersionShowsInTheOnesWithoutTheirOwn(t *testing.T) {
	t.Parallel()

	m := press(stateModel(t, phpini.LoadOff, phpini.LoadOff), "space")
	one := press(m, "right")

	if got, want := rowOf(one, "ext"), "■ ext turns on not saved"; got != want {
		t.Errorf("8.4 shows %q, want %q", got, want)
	}

	// The same key asks in 8.4 for what is opposite to what it will have.
	opposite := press(one, "space")
	if got, want := rowOf(opposite, "ext"), "□ ext turns off not saved"; got != want || opposite.Pending() != 2 {
		t.Errorf("8.4 asked off shows %q with %d changes, want %q and 2", got, opposite.Pending(), want)
	}

	all := press(opposite, "left")
	if got, want := rowOf(all, "ext"), "■ ext turns on not saved, off in PHP 8.4"; got != want {
		t.Errorf("every version shows %q, want %q", got, want)
	}

	if got, want := rowOf(press(all, "right", "right"), "ext"), "■ ext turns on not saved"; got != want {
		t.Errorf("8.5 shows %q, want %q", got, want)
	}
}
