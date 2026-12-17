package phpini

import "strings"

// settingKeys returns the directives that text lists in its [settings] table,
// in the order its lines write them, as the line editor reads the lines. A key
// that the editor does not read, like one inside an inline table, is not among
// them.
func settingKeys(text []byte) []string {
	_, body := cutByteOrderMark(string(text))

	var keys []string

	current := ""

	for line := range strings.SplitSeq(body, "\n") {
		if name, ok := headerName(line); ok {
			current = name

			continue
		}

		if key, _, ok := parseKeyLine(line); ok && current == settingsTable {
			keys = append(keys, key)
		}
	}

	return keys
}

// settingOrder gives each directive that a file lists its place: the ones of
// the global layer first, then what the layer of each column adds, in the order
// of the columns. A directive that several files list keeps the place of the
// first one.
func settingOrder(global []string, columns []settingColumn) map[string]int {
	order := map[string]int{}

	place := func(keys []string) {
		for _, key := range keys {
			if _, listed := order[key]; !listed {
				order[key] = len(order)
			}
		}
	}

	place(global)

	for _, col := range columns {
		place(col.keys)
	}

	return order
}

// placeOf returns the place of directive in order: the one that settingOrder
// gave it, or the one after the last when no file lists it.
func placeOf(order map[string]int, directive string) int {
	if place, listed := order[directive]; listed {
		return place
	}

	return len(order)
}

// readOrderedLayer reads the layer file at path as ReadLayer does, and returns
// too the directives that the file lists, in its order.
func readOrderedLayer(path string) (Layer, []string, error) {
	text, err := readLayerText(path)
	if err != nil {
		return Layer{}, nil, err
	}

	layer, err := parseLayer(path, text)

	return layer, settingKeys(text), err
}
