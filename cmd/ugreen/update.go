package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

// Update commands follow read-modify-write semantics: they read the
// current state, apply only the fields named on the command line, and send
// the result back verbatim. The helpers here implement the two halves of
// that rule for any domain: overlay* applies a scalar flag to a copy of
// the current value, and the listFlags/editList pair edits list fields
// incrementally (issue #10).

// overlayString sets dst to value when the named flag was passed.
func overlayString(cmd *cobra.Command, flag string, dst *string, value string) {
	if cmd.Flags().Changed(flag) {
		*dst = value
	}
}

// overlayInt sets dst to value when the named flag was passed.
func overlayInt(cmd *cobra.Command, flag string, dst *int, value int) {
	if cmd.Flags().Changed(flag) {
		*dst = value
	}
}

// overlayInt64 sets dst to value when the named flag was passed.
func overlayInt64(cmd *cobra.Command, flag string, dst *int64, value int64) {
	if cmd.Flags().Changed(flag) {
		*dst = value
	}
}

// overlayBool sets dst to value when the named flag was passed.
func overlayBool(cmd *cobra.Command, flag string, dst *bool, value bool) {
	if cmd.Flags().Changed(flag) {
		*dst = value
	}
}

// listFlags is the parsed value of a --set-<field> / --add-<field> /
// --rm-<field> flag group for one list field. The list's existing setter
// (e.g. --local-path) can stand in for --set-<field>; registerEdits adds
// only the incremental add/rm flags in that case.
type listFlags struct {
	set []string
	add []string
	rm  []string
}

// register adds the full --set/--add/--rm group for a list field.
func (l *listFlags) register(cmd *cobra.Command, field, label string) {
	cmd.Flags().StringArrayVar(&l.set, "set-"+field, nil,
		"replace the "+label+" list (repeatable; an empty value clears an optional list)")
	l.registerEdits(cmd, field, label)
}

// registerEdits adds only the --add/--rm flags, for a list whose setter is
// an existing flag.
func (l *listFlags) registerEdits(cmd *cobra.Command, field, label string) {
	cmd.Flags().StringArrayVar(&l.add, "add-"+field, nil,
		"append a value to the "+label+" list (repeatable)")
	cmd.Flags().StringArrayVar(&l.rm, "rm-"+field, nil,
		"remove matching values from the "+label+" list (repeatable; object lists take match=<field>=<value>[,<field>=<value>])")
}

// changed reports whether any --set/--add/--rm flag for field was passed.
func (l *listFlags) changed(cmd *cobra.Command, field string) bool {
	return cmd.Flags().Changed("set-"+field) ||
		cmd.Flags().Changed("add-"+field) ||
		cmd.Flags().Changed("rm-"+field)
}

// applyStrings applies the flag group to a string list. legacy names an
// existing flag that also replaces the whole list (e.g. --local-path);
// passing it and --set-<field> together is rejected as ambiguous.
func (l *listFlags) applyStrings(cmd *cobra.Command, field, legacy string, current, legacyValues []string) ([]string, error) {
	legacySet := legacy != "" && cmd.Flags().Changed(legacy)
	genericSet := cmd.Flags().Changed("set-" + field)
	if legacySet && genericSet {
		return nil, fmt.Errorf("use only one of --%s and --set-%s", legacy, field)
	}
	replacement := l.set
	if legacySet {
		replacement = legacyValues
	}
	return editStrings(current, replacement, legacySet || genericSet, l.add, l.rm)
}

// applyInts applies the full flag group to an int list.
func (l *listFlags) applyInts(cmd *cobra.Command, field string, current []int) ([]int, error) {
	return editInts(current, l.set, cmd.Flags().Changed("set-"+field), l.add, l.rm)
}

// isClear reports whether a --set value list is the single empty value
// that clears an optional list.
func isClear(values []string) bool {
	return len(values) == 1 && values[0] == ""
}

// editStrings applies a list-flag group to a string list. replace selects
// the --set value (or the list's existing setter) as the new base; an
// empty replacement clears the list.
func editStrings(current, replacement []string, replace bool, add, rm []string) ([]string, error) {
	if replace && isClear(replacement) {
		replacement = nil
	}
	return editList(current, replacement, replace, add, rm, listSpec[string]{
		parse: func(s string) (string, error) { return s, nil },
		equal: func(a, b string) bool { return a == b },
	})
}

// editInts applies a list-flag group to an int list.
func editInts(current []int, replacement []string, replace bool, add, rm []string) ([]int, error) {
	parse := func(s string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return 0, fmt.Errorf("invalid integer %q", s)
		}
		return n, nil
	}
	var repl []int
	if replace && !isClear(replacement) {
		for _, raw := range replacement {
			n, err := parse(raw)
			if err != nil {
				return nil, err
			}
			repl = append(repl, n)
		}
	}
	return editList(current, repl, replace, add, rm, listSpec[int]{
		parse: parse,
		equal: func(a, b int) bool { return a == b },
	})
}

// listSpec describes how to edit one list type. parse converts a flag value
// into an item; fields returns an item's matchable fields (nil for a scalar
// list) and known lists those field names for an object list; equal
// compares scalar items.
type listSpec[T any] struct {
	parse  func(string) (T, error)
	fields func(T) map[string]string
	known  []string
	equal  func(T, T) bool
}

// editList applies a list-flag group to current generically:
//
//   - replace (with replacement) discards the current entries;
//   - add parses and appends each value;
//   - rm removes entries equal to a bare value (scalar lists) or matching
//     a match=<field>=<value> selector (object lists, detected by fields
//     being non-nil).
//
// The returned list never aliases current, so a caller can keep the
// read state intact. An object list must declare its matchable fields in
// known, so a misspelled selector is rejected even when the list is empty.
func editList[T any](
	current, replacement []T,
	replace bool,
	add, rm []string,
	spec listSpec[T],
) ([]T, error) {
	if spec.fields != nil && len(spec.known) == 0 {
		return nil, fmt.Errorf("object list has no matchable fields")
	}
	out := make([]T, 0, len(current)+len(add))
	if replace {
		out = append(out, replacement...)
	} else {
		out = append(out, current...)
	}
	for _, raw := range add {
		item, err := spec.parse(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	for _, raw := range rm {
		if spec.fields == nil {
			if strings.HasPrefix(raw, "match=") {
				return nil, fmt.Errorf("--rm value %q uses a match= selector, which applies to object lists only", raw)
			}
			item, err := spec.parse(raw)
			if err != nil {
				return nil, err
			}
			out = removeWhere(out, func(x T) bool { return spec.equal(x, item) })
			continue
		}
		sel, ok, err := parseMatch(raw)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("--rm value %q needs a match=<field>=<value> selector for an object list", raw)
		}
		for key := range sel {
			if !slices.Contains(spec.known, key) {
				return nil, fmt.Errorf("unknown match field %q (known: %s)", key, strings.Join(spec.known, ", "))
			}
		}
		out = removeWhere(out, func(x T) bool { return matchFields(spec.fields(x), sel) })
	}
	return out, nil
}

// removeWhere returns the entries of items that drop rejects.
func removeWhere[T any](items []T, drop func(T) bool) []T {
	kept := make([]T, 0, len(items))
	for _, item := range items {
		if !drop(item) {
			kept = append(kept, item)
		}
	}
	return kept
}

// parseMatch parses a match=<field>=<value>[,<field>=<value>] selector.
// ok is false when s is not a match= selector at all.
func parseMatch(s string) (sel map[string]string, ok bool, err error) {
	const prefix = "match="
	rest, found := strings.CutPrefix(s, prefix)
	if !found {
		return nil, false, nil
	}
	if rest == "" {
		return nil, true, fmt.Errorf("empty match= selector")
	}
	sel = make(map[string]string)
	for _, pair := range strings.Split(rest, ",") {
		key, value, found := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !found || key == "" {
			return nil, true, fmt.Errorf("invalid match pair %q (want <field>=<value>)", pair)
		}
		if _, duplicate := sel[key]; duplicate {
			return nil, true, fmt.Errorf("duplicate match field %q", key)
		}
		sel[key] = value
	}
	return sel, true, nil
}

// matchFields reports whether fields satisfies every selector pair.
func matchFields(fields, sel map[string]string) bool {
	for key, want := range sel {
		if got, ok := fields[key]; !ok || got != want {
			return false
		}
	}
	return true
}
