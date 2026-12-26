package composer

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

func TestReason_OfPhpvReadsInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	command := globalCommand{action: updateAction, pkg: "un nombre", args: []string{"update", "un nombre"}}

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "exit_code", err: command.failed(255, nil), want: "Composer no pudo actualizar un nombre: código de salida 255"},
		{name: "bad_name", err: command.checkName("un nombre"), want: "Composer no pudo actualizar un nombre: un nombre no es el nombre de un paquete"},
		{
			name: "status",
			err:  &searchError{reason: searchReason(&download.StatusError{Code: http.StatusBadGateway})},
			want: "No se pudo buscar paquetes en packagist.org: respondió con el estado 502",
		},
		{
			name: "words_of_the_system",
			err:  &searchError{reason: searchReason(errors.New("no such host"))},
			want: "No se pudo buscar paquetes en packagist.org: no such host",
		},
	}

	translator, err := i18n.New("es")
	if err != nil {
		t.Fatalf("New(es) error = %v", err)
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out := console.New(console.Options{Stdout: io.Discard, Stderr: io.Discard, Stdin: strings.NewReader(""), Translator: translator})

			if message := out.Diagnose(tc.err, ErrorTable()).Message; message != tc.want {
				t.Errorf("Diagnose of %v = %q, want %q", tc.err, message, tc.want)
			}
		})
	}
}
