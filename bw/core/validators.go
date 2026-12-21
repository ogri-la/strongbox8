package core

import (
	"errors"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

// returns an error if the given `_val` is not the path of a directory that exists.
func IsDirValidator(_val any) error {
	slog.Debug("validating dir", "val", _val)
	val, is_str := _val.(string)
	if !is_str {
		return errors.New("value is not a string")
	}

	if strings.TrimSpace(val) == "" {
		return errors.New("value is empty")
	}

	stat, err := os.Stat(val)
	if err == nil && stat.IsDir() {
		return nil
	}
	return errors.New("not a directory")
}

func AlwaysTrueValidator(_ any) error {
	return nil
}

// returns an error if the given `_val` is an empty `Result`.
// panics if `_val` is not a `*Result`.
func HasResultValidator(_val any) error {
	if _val.(*Result).IsEmpty() {
		return errors.New("result not found")
	}
	return nil
}

// returns an error if the given `file` does not exist.
// takes a string rather than an `any`, so it is not a `PredicateFn`.
func FileExistsValidator(file string) error {
	_, err := os.Stat(file)
	if err != nil {
		return err
	}
	return nil
}

var is_truthy_falsey_regex = regexp.MustCompile(`(?i)^\s*(true|false|yes|no)\s*$`)

// returns an error if the given `_val` is not one of 'true', 'false', 'yes' or 'no',
// case insensitive and ignoring surrounding whitespace.
func IsTruthyFalsey(_val any) error {
	val, is_str := _val.(string)
	if !is_str {
		return errors.New("value must be a string")
	}
	if !is_truthy_falsey_regex.MatchString(val) {
		return errors.New("value must be 'true' or 'false' or 'yes' or 'no', etc (case insensitive)")
	}
	return nil
}
