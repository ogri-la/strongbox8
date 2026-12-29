package core

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// a name and value held by an item, for showing the item as it is. a tree: a value that holds
// others has `Children`.
type RawValue struct {
	Name     string
	Text     string // empty for a value holding named values, and for one that is empty
	Children []RawValue
}

// a value that is not a list or an object, as text.
func scalar_text(token json.Token) string {
	switch val := token.(type) {
	case nil:
		return ""
	case string:
		return val
	default:
		return fmt.Sprint(val)
	}
}

// orders numbers by value and anything else as text.
func compare_scalar_text(a, b string) int {
	x, x_err := strconv.ParseFloat(a, 64)
	y, y_err := strconv.ParseFloat(b, 64)
	if x_err == nil && y_err == nil {
		return cmp.Or(cmp.Compare(x, y), strings.Compare(a, b))
	}
	return strings.Compare(a, b)
}

// returns the next value in `dec` under the name `name`, and whether it is a list or an object.
func read_raw_value(dec *json.Decoder, name string) (RawValue, bool, error) {
	out := RawValue{Name: name}
	token, err := dec.Token()
	if err != nil {
		return out, false, err
	}
	delim, is_delim := token.(json.Delim)
	if !is_delim {
		out.Text = scalar_text(token)
		return out, false, nil
	}
	is_object := delim == '{'
	is_plain := !is_object // a list of values that hold no others
	for i := 1; dec.More(); i++ {
		child_name := strconv.Itoa(i)
		if is_object {
			key, err := dec.Token()
			if err != nil {
				return out, false, err
			}
			child_name = scalar_text(key)
		}
		child, nested, err := read_raw_value(dec, child_name)
		if err != nil {
			return out, true, err
		}
		is_plain = is_plain && !nested
		out.Children = append(out.Children, child)
	}
	if _, err := dec.Token(); err != nil { // the closing delimiter
		return out, false, err
	}
	switch {
	case is_object || len(out.Children) == 0:
	case is_plain:
		text_list := []string{}
		for _, child := range out.Children {
			text_list = append(text_list, child.Text)
		}
		slices.SortFunc(text_list, compare_scalar_text)
		out.Text = strings.Join(text_list, ", ")
		out.Children = nil
	default:
		out.Text = "1 item"
		if num := len(out.Children); num > 1 {
			out.Text = fmt.Sprintf("%d items", num)
		}
	}
	return out, true, nil
}

// returns the names and values `item` holds, in the order it declares them, as `encoding/json`
// sees them: a field that is not exported is left out.
// a list of plain values is one value, sorted, because a set has no order of its own.
// an item that is a single value is named "value".
// returns an error when the item cannot be written as JSON.
func RawData(item any) ([]RawValue, error) {
	b, err := json.Marshal(item)
	if err != nil {
		return nil, fmt.Errorf("item has no raw data: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // large numbers keep every digit
	root, _, err := read_raw_value(dec, "value")
	if err != nil {
		return nil, fmt.Errorf("failed to read raw data: %w", err)
	}
	if b[0] == '{' {
		return root.Children, nil
	}
	return []RawValue{root}, nil
}
