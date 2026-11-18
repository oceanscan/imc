// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

// Checks IMC.xml for mistakes that IMC.xsd cannot express: duplicated
// identifiers, and references to types, enumerations, bitfields, units or
// messages that do not exist.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Issue is a problem found in the specification.
type Issue struct {
	Error   bool // false for a warning
	Where   string
	Message string
}

func (i Issue) String() string {
	level := "warning"
	if i.Error {
		level = "error"
	}
	return fmt.Sprintf("%s: %s: %s", level, i.Where, i.Message)
}

// Check returns the problems of a specification.
func Check(s *Spec) []Issue {
	var out []Issue
	add := func(err bool, where, format string, args ...any) {
		out = append(out, Issue{Error: err, Where: where, Message: fmt.Sprintf(format, args...)})
	}

	if s.Version == "" {
		add(true, "messages", "missing version attribute")
	}

	ids := map[int]string{}
	names := map[string]bool{}
	for _, m := range s.Messages {
		where := fmt.Sprintf("message %s (%d)", m.Abbrev, m.ID)
		if m.ID < 0 || m.ID >= 65535 {
			add(true, where, "identification number out of range 0…65534")
		}
		if other, ok := ids[m.ID]; ok {
			add(true, where, "identification number already used by %s", other)
		}
		ids[m.ID] = m.Abbrev
		if names[m.Abbrev] {
			add(true, where, "abbreviation used by another message")
		}
		names[m.Abbrev] = true
		if s.groups[m.Abbrev] != nil {
			add(true, where, "abbreviation is also a message group")
		}
		if m.Abbrev == "" || m.Name == "" {
			add(true, where, "missing name or abbreviation")
		}
		for _, f := range m.Flags {
			if _, ok := s.FlagNames[f]; !ok {
				add(true, where, "unknown flag %q", f)
			}
		}
		checkFields(s, where, m.Fields, add)
	}
	checkFields(s, "header", s.Header, add)
	checkFields(s, "footer", s.Footer, add)

	for _, list := range [][]*Def{s.Enums, s.Bitfields} {
		for _, d := range list {
			checkValues(fmt.Sprintf("%s %s", d.Kind, d.Abbrev), d.Kind, d.Values, add)
		}
	}
	for _, g := range s.Groups {
		for _, name := range g.Missing {
			add(true, "message group "+g.Abbrev, "member %s is not a message", name)
		}
	}
	return out
}

func checkFields(s *Spec, where string, fields []*Field, add func(bool, string, string, ...any)) {
	seen := map[string]bool{}
	for _, f := range fields {
		fw := where + " field " + f.Abbrev
		if f.Abbrev == "" || f.Name == "" {
			add(true, fw, "missing name or abbreviation")
		}
		if seen[f.Abbrev] {
			add(true, fw, "abbreviation used by another field of the same message")
		}
		seen[f.Abbrev] = true

		t := s.Type(f.Type)
		if t == nil {
			add(true, fw, "unknown type %q", f.Type)
			continue
		}
		if f.MessageType != "" {
			if f.Type != "message" && f.Type != "message-list" {
				add(true, fw, "message-type given for a field of type %s", f.Type)
			} else if s.Message(f.MessageType) == nil && s.Group(f.MessageType) == nil {
				add(true, fw, "message-type %q is neither a message nor a message group", f.MessageType)
			}
		}
		switch f.Unit {
		case "", "Enumerated", "Bitfield", "TupleList":
		default:
			if s.UnitName(f.Unit) == "" {
				add(false, fw, "unit %q is not in the list of units", f.Unit)
			}
		}
		if f.Kind != "" {
			if f.Def == nil && len(f.Values) == 0 {
				add(true, fw, "%s without values, or with an enum-def/bitfield-def that does not exist", f.Kind)
			}
			if f.Def == nil {
				checkValues(fw, f.Kind, f.Values, add)
			}
			if !strings.HasPrefix(f.Type, "uint") && !strings.HasPrefix(f.Type, "int") {
				add(true, fw, "%s of non-integer type %s", f.Kind, f.Type)
			}
		}
		lo, errLo := strconv.ParseFloat(f.Min, 64)
		hi, errHi := strconv.ParseFloat(f.Max, 64)
		if f.Min != "" && errLo != nil {
			add(true, fw, "min %q is not a number", f.Min)
		}
		if f.Max != "" && errHi != nil {
			add(true, fw, "max %q is not a number", f.Max)
		}
		if errLo == nil && errHi == nil && lo > hi {
			add(true, fw, "min %s is greater than max %s", f.Min, f.Max)
		}
	}
}

func checkValues(where, kind string, values []Value, add func(bool, string, string, ...any)) {
	ids := map[uint64]string{}
	names := map[string]bool{}
	for _, v := range values {
		if _, err := strconv.ParseUint(v.ID, 0, 64); err != nil {
			add(true, where, "value %s: id %q is not a number", v.Abbrev, v.ID)
			continue
		}
		if other, ok := ids[v.Num]; ok {
			add(true, where, "value %s: id %s already used by %s", v.Abbrev, v.ID, other)
		}
		ids[v.Num] = v.Abbrev
		if names[v.Abbrev] {
			add(true, where, "value abbreviation %s used twice", v.Abbrev)
		}
		names[v.Abbrev] = true
	}
}

// runCheck checks an IMC.xml file and returns the exit status.
func runCheck(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	s, err := Parse(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	errors, warnings := 0, 0
	for _, i := range Check(s) {
		fmt.Fprintln(os.Stderr, i)
		if i.Error {
			errors++
		} else {
			warnings++
		}
	}
	fmt.Printf("%s: IMC %s, %d messages: %d errors, %d warnings\n", path, s.Version, len(s.Messages), errors, warnings)
	if errors > 0 {
		return 1
	}
	return 0
}
