package phpmanual

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

// element is one element of a manual file, or a run of its text when it has
// no name. A comment of the file is not there at all.
type element struct {
	name     string
	id       string
	text     string
	children []*element
}

// manualEntities has the entities of the manual that a chosen title or
// sentence may use, as its DTD defines them.
func manualEntities() map[string]string {
	return map[string]string{
		"php.ini": "php.ini", "true": "true", "false": "false", "null": "null",
		"url.rfc": "https://datatracker.ietf.org/doc/html/rfc",
	}
}

// parseXML reads a manual file without its DTD. An entity outside the table
// stays as written, like &url.qdbm;, so a text that needs it can be refused.
func parseXML(path string) (root *element, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	decoder := xml.NewDecoder(file)
	decoder.Strict = false
	decoder.Entity = manualEntities()

	root = &element{}
	stack := []*element{root}

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return root, nil
		}

		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}

		stack = grow(stack, token)
	}
}

// grow adds token to the open element, the last of stack, and returns the
// elements that are open after it.
func grow(stack []*element, token xml.Token) []*element {
	open := stack[len(stack)-1]

	switch token := token.(type) {
	case xml.StartElement:
		child := &element{name: token.Name.Local, id: xmlID(token.Attr)}
		open.children = append(open.children, child)

		return append(stack, child)
	case xml.EndElement:
		return stack[:max(len(stack)-1, 1)]
	case xml.CharData:
		open.children = append(open.children, &element{text: string(token)})
	}

	return stack
}

func xmlID(attributes []xml.Attr) string {
	for _, a := range attributes {
		if a.Name.Local == "id" {
			return a.Value
		}
	}

	return ""
}

// all returns every element named name under e, in the order of the file.
func (e *element) all(name string) []*element {
	var found []*element

	for _, child := range e.children {
		if child.name == name {
			found = append(found, child)
		}

		found = append(found, child.all(name)...)
	}

	return found
}

// plain returns the text of e up to its first block element, with every run
// of blanks as one space. A reference with no text of its own, which the
// manual fills in when it is built, stays as &name; so it is refused.
func (e *element) plain() string {
	var text strings.Builder
	e.write(&text)

	return strings.Join(strings.Fields(text.String()), " ")
}

// write reports whether a block element ended the text.
func (e *element) write(text *strings.Builder) (ended bool) {
	for _, child := range e.children {
		switch {
		case child.name == "":
			text.WriteString(child.text)
		case isBlock(child.name):
			return true
		case len(child.children) == 0 && (child.name == "xref" || child.name == "link"):
			text.WriteString("&" + child.name + ";")
		case child.write(text):
			return true
		}
	}

	return false
}

func isBlock(name string) bool {
	switch name {
	case "para", "simpara", "itemizedlist", "orderedlist", "simplelist", "variablelist", "example",
		"informalexample", "programlisting", "screen", "table", "informaltable", "literallayout",
		"synopsis", "blockquote", "section", "note", "warning", "caution", "tip", "important":
		return true
	}

	return false
}

// paragraphs returns the text of the paragraphs of e, the entry of a
// directive or an introduction. A note or a warning is not part of them.
func (e *element) paragraphs() []string {
	var found []string

	for _, child := range e.children {
		switch child.name {
		case "para", "simpara":
			found = append(found, child.plain())
		case "section", "formalpara":
			found = append(found, child.paragraphs()...)
		}
	}

	return found
}

// The manual writes some references without a text and fills it in when it
// is built: a sentence with one is not the manual's text.
func TestElement_PlainKeepsAnEmptyReference(t *testing.T) {
	t.Parallel()

	paragraph := &element{name: "para", children: []*element{
		{text: "See the \n  "},
		{name: "xref"},
		{text: " page: "},
		{name: "itemizedlist"},
		{text: "after the list"},
	}}

	if got, want := paragraph.plain(), "See the &xref; page:"; got != want {
		t.Errorf("plain() = %q, want %q", got, want)
	}
}
