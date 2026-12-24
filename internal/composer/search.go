package composer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/joalvm/phpv/internal/download"
)

const (
	// packagistURL is the base URL of packagist.org.
	packagistURL = "https://packagist.org"

	// searchResults is how many packages a search asks for.
	searchResults = 15
)

// FoundPackage is a package that a search of packagist.org returned.
type FoundPackage struct {
	// Name is the name that composer global require takes.
	Name string

	// Description is one line of printable text, or "".
	Description string

	// Downloads is how many times the package was downloaded.
	Downloads int
}

// SearchPackages asks packagist.org for the packages that match text, and
// returns them in its order, without the virtual ones, which nobody can
// require, and without a name that is no package. A text with nothing but
// spaces asks nothing. A search that does not end in a list is an error that
// says why.
func (s *Service) SearchPackages(ctx context.Context, text string) ([]FoundPackage, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}

	address := s.packagist + "/search.json?q=" + url.QueryEscape(text) + "&per_page=" + strconv.Itoa(searchResults)

	body, err := s.client.Text(ctx, address)
	if ctx.Err() != nil {
		return nil, fmt.Errorf("search packages: %w", ctx.Err())
	}

	if err != nil {
		return nil, &searchError{reason: searchReason(err), err: err}
	}

	found, err := readSearch(body)
	if err != nil {
		return nil, &searchError{reason: ownReason("its answer is no list of results", "composer.search_no_list"), err: err}
	}

	return found, nil
}

// searchReason says why err left a search without its answer, without the
// address, which holds what was typed.
func searchReason(err error) reason {
	if status, ok := errors.AsType[*download.StatusError](err); ok {
		return ownReason("it answered with status "+strconv.Itoa(status.Code), "composer.search_status", status.Code)
	}

	if failed, ok := errors.AsType[*url.Error](err); ok {
		return reason{words: failed.Err.Error()}
	}

	return reason{words: err.Error()}
}

// readSearch returns the packages of the answer of a search in body.
func readSearch(body string) ([]FoundPackage, error) {
	var answer struct {
		Results []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Downloads   int    `json:"downloads"`
			Virtual     bool   `json:"virtual"`
		} `json:"results"`
	}

	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		return nil, fmt.Errorf("read the answer of a search: %w", err)
	}

	if answer.Results == nil {
		return nil, errors.New("read the answer of a search: it holds no results")
	}

	var found []FoundPackage

	for _, result := range answer.Results {
		if result.Virtual || !packageName.MatchString(result.Name) {
			continue
		}

		found = append(found, FoundPackage{Name: result.Name, Description: plainLine(result.Description), Downloads: result.Downloads})
	}

	return found, nil
}

// plainLine returns text as one line that a terminal can print: its line
// breaks, tabs and spaces in a row are one space, and what does not print is
// gone. Its accents stay.
func plainLine(text string) string {
	kept := strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case !unicode.IsPrint(r):
			return -1
		default:
			return r
		}
	}, text)

	return strings.Join(strings.Fields(kept), " ")
}
