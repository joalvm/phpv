// Command standin is the phpv.exe that the tests of the install script put in
// a fake release. It records the arguments it runs with and exits with the
// code that its environment asks for, so a test sees what the script did
// with phpv.exe without the real phpv touching the machine.
package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

func main() {
	// hold runs until its input closes, like a phpv that stays open in a
	// terminal.
	if len(os.Args) == 2 && os.Args[1] == "hold" {
		fmt.Println("ready")

		_, _ = io.Copy(io.Discard, os.Stdin)

		return
	}

	if path := os.Getenv("PHPV_STANDIN_LOG"); path != "" {
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "standin:", err)
			os.Exit(3)
		}

		fmt.Fprintln(file, strings.Join(os.Args[1:], " "))

		_ = file.Close()
	}

	code, err := strconv.Atoi(os.Getenv("PHPV_STANDIN_EXIT"))
	if err != nil {
		code = 0
	}

	fmt.Println("standin: ran with", strings.Join(os.Args[1:], " "))
	os.Exit(code)
}
