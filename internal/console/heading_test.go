package console

import (
	"errors"
	"fmt"
	"testing"
)

func TestHeading_OpensWithTheBadgeOfPhpvAndTheNameStrong(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
		want string
	}{
		{
			name: "without_color",
			opts: Options{Translator: english()},
			want: "\n  PHPV  acme/shop-api\n",
		},
		{
			name: "with_color",
			opts: Options{Translator: english(), Color: true},
			want: "\n  \x1b[1;97;48;5;24m PHPV \x1b[0m  \x1b[1macme/shop-api\x1b[0m\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, stdout, _ := blocksConsole(tc.opts)
			if err := c.Heading("acme/shop-api"); err != nil {
				t.Fatalf("Heading() error = %v", err)
			}

			if got := stdout.String(); got != tc.want {
				t.Errorf("Heading() wrote %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHeading_PrintsTheNameAsItIs(t *testing.T) {
	t.Parallel()

	c, stdout, _ := blocksConsole(Options{Translator: english()})
	if err := c.Heading("`php` %s"); err != nil {
		t.Fatalf("Heading() error = %v", err)
	}

	if got, want := stdout.String(), "\n  PHPV  `php` %s\n"; got != want {
		t.Errorf("Heading() wrote %q, want %q", got, want)
	}
}

func TestChain_PrintsTheWholeChainAsFaintDetailOnStdout(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("apply the changes: %w", fmt.Errorf("write the layer: %w", errors.New("boom")))

	c, stdout, stderr := blocksConsole(Options{Translator: english(), Color: true})
	if got := c.Chain(err); got != nil {
		t.Fatalf("Chain() error = %v", got)
	}

	if want := "\n  \x1b[90merror chain: apply the changes: write the layer: boom\x1b[0m\n"; stdout.String() != want {
		t.Errorf("Chain() wrote %q on stdout, want %q", stdout.String(), want)
	}

	if stderr.Len() != 0 {
		t.Errorf("Chain() wrote %q on stderr, want nothing", stderr.String())
	}
}
