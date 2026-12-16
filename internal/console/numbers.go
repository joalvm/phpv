package console

import (
	"strconv"
	"strings"
	"time"
)

// bytesInMegabyte is a megabyte, as the terminal spec counts it.
const bytesInMegabyte = 1 << 20

// Megabytes returns size as the megabytes it is, with one decimal and the
// decimal mark of the language, like 32.7 MB.
func (c *Console) Megabytes(size int64) string {
	return c.opts.Translator.Text("console.megabytes", c.decimal(float64(size)/bytesInMegabyte))
}

// Elapsed returns d as the time a step took: whole milliseconds under one
// second, like 98 ms, and seconds with one decimal otherwise, like 2.4 s.
func (c *Console) Elapsed(d time.Duration) string {
	if milliseconds := d.Round(time.Millisecond).Milliseconds(); milliseconds < 1000 {
		return c.opts.Translator.Text("console.milliseconds", milliseconds)
	}

	return c.opts.Translator.Text("console.seconds", c.decimal(d.Seconds()))
}

// decimal returns value with one decimal, written with the decimal mark of
// the language.
func (c *Console) decimal(value float64) string {
	return strings.Replace(strconv.FormatFloat(value, 'f', 1, 64), ".", c.opts.Translator.Text("console.decimal_mark"), 1)
}
