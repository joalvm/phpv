package consoletest

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestMain registers the -update flag that Golden and Picture read.
func TestMain(m *testing.M) {
	if flag.Lookup("update") == nil {
		flag.Bool("update", false, "rewrite the files that the tests compare with")
	}

	m.Run()
}

// element is an element of a picture: its name, its attributes and the text in
// it.
type element struct {
	name, text string
	attrs      map[string]string
}

// elements returns the elements of the picture of output, as an XML parser
// reads it.
func elements(t *testing.T, output string) []element {
	t.Helper()

	picture, err := drawing(output)
	if err != nil {
		t.Fatalf("drawing(%q) error = %v", output, err)
	}

	var (
		found  []element
		reader = xml.NewDecoder(bytes.NewReader(picture))
	)

	for {
		token, err := reader.Token()
		if errors.Is(err, io.EOF) {
			return found
		}

		if err != nil {
			t.Fatalf("the picture of %q is no XML: %v\n%s", output, err, picture)
		}

		switch part := token.(type) {
		case xml.StartElement:
			e := element{name: part.Name.Local, attrs: map[string]string{}}
			for _, attr := range part.Attr {
				e.attrs[attr.Name.Local] = attr.Value
			}

			found = append(found, e)
		case xml.CharData:
			if text := strings.Trim(string(part), "\n"); text != "" {
				found[len(found)-1].text += text
			}
		}
	}
}

// named returns the elements of the picture of output with that name.
func named(t *testing.T, output, name string) []element {
	t.Helper()

	var found []element

	for _, e := range elements(t, output) {
		if e.name == name {
			found = append(found, e)
		}
	}

	return found
}

func TestDrawing_GivesEachToneAndBadgeItsColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, codes, fill, back, weight string
	}{
		{"plain", "0", "#e6edf3", "", ""},
		{"strong", "1", "#ffffff", "", "bold"},
		{"good", "32", "#3fb950", "", ""},
		{"good_strong", "1;32", "#3fb950", "", "bold"},
		{"bad", "91", "#ff7b72", "", ""},
		{"bad_strong", "1;91", "#ff7b72", "", "bold"},
		{"warning", "33", "#d29922", "", ""},
		{"warning_strong", "1;33", "#d29922", "", "bold"},
		{"accent", "36", "#39c5cf", "", ""},
		{"accent_strong", "1;36", "#39c5cf", "", "bold"},
		{"faint", "90", "#8b949e", "", ""},
		{"faint_strong", "1;90", "#8b949e", "", "bold"},
		{"rule", "2;90", "#7d8590", "", ""},
		{"badge_title", "1;97;48;5;24", "#ffffff", "#005f87", "bold"},
		{"badge_info", "1;97;44", "#ffffff", "#1f6feb", "bold"},
		{"badge_done", "1;38;5;16;42", "#000000", "#3fb950", "bold"},
		{"badge_warning", "1;38;5;16;43", "#000000", "#d29922", "bold"},
		{"badge_error", "1;97;41", "#ffffff", "#b62324", "bold"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			output := "\x1b[" + tc.codes + "mab\x1b[0m"

			texts := named(t, output, "text")
			if len(texts) != 1 {
				t.Fatalf("the picture of %q has %d texts, want 1", output, len(texts))
			}

			got := [2]string{texts[0].attrs["fill"], texts[0].attrs["font-weight"]}
			if want := [2]string{tc.fill, tc.weight}; got != want {
				t.Errorf("the text of %q has fill and weight %q, want %q", output, got, want)
			}

			// The window is the first rectangle, and the badge the second.
			back := ""
			if rects := named(t, output, "rect"); len(rects) > 1 {
				back = rects[1].attrs["fill"]
			}

			if back != tc.back {
				t.Errorf("the badge of %q has the color %q, want %q", output, back, tc.back)
			}
		})
	}
}

func TestDrawing_FailsOnAColorThatNoToneHas(t *testing.T) {
	t.Parallel()

	for _, codes := range []string{"35", "1;35", "45"} {
		if _, err := drawing("\x1b[" + codes + "mab\x1b[0m"); err == nil {
			t.Errorf("drawing() of the color %s gave no error", codes)
		}
	}
}

// luminance returns the relative luminance of a color like #0d1117, as WCAG
// defines it.
func luminance(t *testing.T, color string) float64 {
	t.Helper()

	rgb, err := strconv.ParseUint(strings.TrimPrefix(color, "#"), 16, 32)
	if err != nil {
		t.Fatalf("read the color %q: %v", color, err)
	}

	total := 0.0

	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		channel := float64(rgb>>(16-8*i)&0xff) / 255
		if channel <= 0.04045 {
			total += weight * channel / 12.92
		} else {
			total += weight * math.Pow((channel+0.055)/1.055, 2.4)
		}
	}

	return total
}

func TestPaints_ReadsOnWhatIsBehindIt(t *testing.T) {
	t.Parallel()

	for tone, look := range paints() {
		back := look.back
		if back == "" {
			back = background
		}

		light, dark := luminance(t, look.fill), luminance(t, back)
		if light < dark {
			light, dark = dark, light
		}

		if contrast := (light + 0.05) / (dark + 0.05); contrast < 4.5 {
			t.Errorf("the tone %q has %s on %s, a contrast of %.2f, want at least 4.5", tone, look.fill, back, contrast)
		}
	}
}

func TestDrawing_KeepsEveryCharacterAtItsColumn(t *testing.T) {
	t.Parallel()

	output := `a & <b> "c" 'd'` + "\nñ é ● ■ □ │ ›\n"
	want := []string{
		"a@18", "&@36", "<@54", "b@63", ">@72", `"@90`, "c@99", `"@108`, "'@126", "d@135", "'@144",
		"ñ@18", "é@36", "●@54", "■@72", "□@90", "│@108", "›@126",
	}

	var got []string

	for _, text := range named(t, output, "text") {
		columns := strings.Fields(text.attrs["x"])

		for i, char := range []rune(text.text) {
			got = append(got, fmt.Sprintf("%c@%s", char, columns[i]))
		}
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the characters and their columns (-want +got):\n%s", diff)
	}
}

func TestDrawing_StretchesTheLineOfABoxOverItsColumns(t *testing.T) {
	t.Parallel()

	texts := named(t, "a───b", "text")
	if len(texts) != 3 {
		t.Fatalf("the picture of a───b has %d texts, want 3", len(texts))
	}

	got := []string{texts[1].text, texts[1].attrs["x"], texts[1].attrs["textLength"]}
	if diff := cmp.Diff([]string{"───", "27", "27"}, got); diff != "" {
		t.Errorf("the line of the box (-want +got):\n%s", diff)
	}
}

func TestDrawing_FitsItsWindowToTheLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, output, width, height, title string
	}{
		{"empty", "", "216", "50", "An empty terminal"},
		{"wide", strings.Repeat("x", 200), "1836", "70", strings.Repeat("x", 200)},
		{"title_of_two_lines", "\n  PHPV    active\n\n  1 Versions\n  more\n", "216", "130", "PHPV active, 1 Versions"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			window := named(t, tc.output, "svg")[0]
			got := []string{window.attrs["width"], window.attrs["height"], named(t, tc.output, "title")[0].text}

			if diff := cmp.Diff([]string{tc.width, tc.height, tc.title}, got); diff != "" {
				t.Errorf("the width, height and title (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDrawing_GivesTheSameBytesEachTime(t *testing.T) {
	t.Parallel()

	output := "\x1b[1;97;44m PHPV \x1b[0m \x1b[32mactive\x1b[0m ───\n"

	first, err := drawing(output)
	if err != nil {
		t.Fatalf("drawing(%q) error = %v", output, err)
	}

	for range 20 {
		again, err := drawing(output)
		if err != nil || !bytes.Equal(first, again) {
			t.Fatalf("drawing(%q) twice = %q and %q, %v, want the same bytes", output, first, again, err)
		}
	}
}

// reporter is a test that keeps what Picture reports.
type reporter struct {
	testing.TB

	reported []string
}

func (r *reporter) Errorf(format string, args ...any) {
	r.reported = append(r.reported, fmt.Sprintf(format, args...))
}

// It moves to a folder of its own and sets -update, so it runs alone.
func TestPicture_WritesTheImageWithUpdateAndFailsOnOneChangedByHand(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "docs", "assets")

	if err := os.MkdirAll(assets, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "go.mod"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Chdir(root)

	asked := flag.Lookup("update").Value.String()

	t.Cleanup(func() { _ = flag.Set("update", asked) })

	compare := func(update string) []string {
		if err := flag.Set("update", update); err != nil {
			t.Fatal(err)
		}

		got := &reporter{TB: t}
		Picture(got, "screen", "phpv")

		return got.reported
	}

	if reported := compare("true"); len(reported) != 0 {
		t.Fatalf("Picture() with -update reported %q", reported)
	}

	if reported := compare("false"); len(reported) != 0 {
		t.Fatalf("Picture() of the image that it wrote reported %q", reported)
	}

	image := filepath.Join(assets, "screen.svg")

	written, err := os.ReadFile(image)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(image, bytes.Replace(written, []byte(">phpv<"), []byte(">pvm<"), 1), 0o600); err != nil {
		t.Fatal(err)
	}

	if reported := compare("false"); len(reported) != 1 {
		t.Errorf("Picture() of an image changed by hand reported %q, want one failure", reported)
	}
}
