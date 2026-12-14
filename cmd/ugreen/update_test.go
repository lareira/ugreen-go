package main

// Unit tests for the generic update helpers (issue #10). Read-modify-write
// behavior is asserted through the CLI against the mock in
// syncbackup_test.go; these cover the list-edit machinery itself,
// including the object-list match= selectors that the next nested-list
// domains will use.

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestEditStrings(t *testing.T) {
	current := []string{"/a", "/b"}
	tests := []struct {
		name        string
		replacement []string
		replace     bool
		add         []string
		rm          []string
		want        []string
		wantErr     bool
	}{
		{name: "no edits keeps current", want: []string{"/a", "/b"}},
		{name: "add appends", add: []string{"/c"}, want: []string{"/a", "/b", "/c"}},
		{name: "rm removes a value", rm: []string{"/a"}, want: []string{"/b"}},
		{name: "rm absent value is a no-op", rm: []string{"/z"}, want: []string{"/a", "/b"}},
		{name: "set replaces", replacement: []string{"/c", "/d"}, replace: true, want: []string{"/c", "/d"}},
		{name: "set empty clears", replacement: []string{""}, replace: true, want: []string{}},
		{name: "match selector on a scalar list errors", rm: []string{"match=name=/a"}, wantErr: true},
		{
			name:        "set then add and rm",
			replacement: []string{"/c", "/d"},
			replace:     true,
			add:         []string{"/e"},
			rm:          []string{"/c"},
			want:        []string{"/d", "/e"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := editStrings(current, tc.replacement, tc.replace, tc.add, tc.rm)
			if tc.wantErr {
				if err == nil {
					t.Fatal("editStrings succeeded, want an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("editStrings: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("editStrings = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEditStringsDoesNotAliasCurrent(t *testing.T) {
	current := []string{"/a", "/b"}
	got, err := editStrings(current, nil, false, nil, []string{"/a"})
	if err != nil {
		t.Fatalf("editStrings: %v", err)
	}
	if current[0] != "/a" || current[1] != "/b" {
		t.Errorf("editStrings mutated current: %v", current)
	}
	if !reflect.DeepEqual(got, []string{"/b"}) {
		t.Errorf("editStrings = %v, want [/b]", got)
	}
}

func TestEditInts(t *testing.T) {
	got, err := editInts([]int{1, 2}, []string{"3", "4"}, true, []string{"5"}, []string{"3"})
	if err != nil {
		t.Fatalf("editInts: %v", err)
	}
	if want := []int{4, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("editInts = %v, want %v", got, want)
	}
}

func TestEditIntsEmptySetClears(t *testing.T) {
	got, err := editInts([]int{1, 2}, []string{""}, true, nil, nil)
	if err != nil {
		t.Fatalf("editInts: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("editInts = %v, want empty", got)
	}
}

func TestEditIntsInvalidValue(t *testing.T) {
	for _, tc := range []struct {
		replacement []string
		replace     bool
		add         []string
		rm          []string
	}{
		{add: []string{"abc"}},
		{rm: []string{"abc"}},
		{replacement: []string{"abc"}, replace: true},
	} {
		if _, err := editInts(nil, tc.replacement, tc.replace, tc.add, tc.rm); err == nil {
			t.Errorf("editInts(replacement=%v, add=%v, rm=%v) succeeded, want an error", tc.replacement, tc.add, tc.rm)
		}
	}
}

func TestParseMatch(t *testing.T) {
	tests := []struct {
		in   string
		want map[string]string
		ok   bool
		err  bool
	}{
		{in: "eth0", ok: false},
		{in: "match=name=eth0", want: map[string]string{"name": "eth0"}, ok: true},
		{in: "match=name=eth0,mtu=9000", want: map[string]string{"name": "eth0", "mtu": "9000"}, ok: true},
		{in: "match=name = eth0", want: map[string]string{"name": "eth0"}, ok: true},
		{in: "match=", ok: true, err: true},
		{in: "match=name", ok: true, err: true},
		{in: "match==eth0", ok: true, err: true},
		{in: "match=name=a,name=b", ok: true, err: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, ok, err := parseMatch(tc.in)
			if tc.err {
				if err == nil {
					t.Fatalf("parseMatch(%q) succeeded, want an error", tc.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseMatch(%q): %v", tc.in, err)
			}
			if ok != tc.ok {
				t.Fatalf("parseMatch(%q) ok = %v, want %v", tc.in, ok, tc.ok)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseMatch(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// testNIC stands in for a nested device/disk/NIC-style list entry.
type testNIC struct {
	Name string
	MTU  int
}

func nicFields(n testNIC) map[string]string {
	return map[string]string{
		"name": n.Name,
		"mtu":  strconv.Itoa(n.MTU),
	}
}

func nicSpec() listSpec[testNIC] {
	return listSpec[testNIC]{
		parse:  func(s string) (testNIC, error) { return testNIC{Name: s}, nil },
		fields: nicFields,
		known:  []string{"name", "mtu"},
		equal:  func(a, b testNIC) bool { return a == b },
	}
}

func TestEditObjectListMatch(t *testing.T) {
	current := []testNIC{{Name: "eth0", MTU: 1500}, {Name: "eth1", MTU: 9000}, {Name: "eth2", MTU: 1500}}
	got, err := editList(current, nil, false, nil, []string{"match=name=eth1"}, nicSpec())
	if err != nil {
		t.Fatalf("editList: %v", err)
	}
	want := []testNIC{{Name: "eth0", MTU: 1500}, {Name: "eth2", MTU: 1500}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("editList = %v, want %v", got, want)
	}
}

func TestEditObjectListMultiFieldMatch(t *testing.T) {
	current := []testNIC{{Name: "eth0", MTU: 1500}, {Name: "eth1", MTU: 9000}, {Name: "eth2", MTU: 1500}}
	got, err := editList(current, nil, false, nil, []string{"match=name=eth0,mtu=1500", "match=mtu=9000"}, nicSpec())
	if err != nil {
		t.Fatalf("editList: %v", err)
	}
	want := []testNIC{{Name: "eth2", MTU: 1500}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("editList = %v, want %v", got, want)
	}
}

func TestEditObjectListRequiresSelector(t *testing.T) {
	current := []testNIC{{Name: "eth0", MTU: 1500}}
	_, err := editList(current, nil, false, nil, []string{"eth0"}, nicSpec())
	if err == nil {
		t.Fatal("editList accepted a bare --rm value for an object list")
	}
}

func TestEditObjectListUnknownField(t *testing.T) {
	current := []testNIC{{Name: "eth0", MTU: 1500}}
	_, err := editList(current, nil, false, nil, []string{"match=naem=eth0"}, nicSpec())
	if err == nil {
		t.Fatal("editList accepted an unknown match field")
	}
	if !strings.Contains(err.Error(), "unknown match field") {
		t.Errorf("editList error = %v, want the unknown-field error", err)
	}
}

func TestEditObjectListUnknownFieldOnEmptyList(t *testing.T) {
	// The schema, not the current entries, decides which fields are valid,
	// so a typo is rejected even when there is nothing to remove.
	_, err := editList([]testNIC(nil), nil, false, nil, []string{"match=naem=eth0"}, nicSpec())
	if err == nil {
		t.Fatal("editList accepted an unknown match field on an empty list")
	}
}

func TestEditObjectListRequiresSchema(t *testing.T) {
	spec := nicSpec()
	spec.known = nil
	_, err := editList([]testNIC{{Name: "eth0", MTU: 1500}}, nil, false, nil, []string{"match=name=eth0"}, spec)
	if err == nil {
		t.Fatal("editList accepted an object list without matchable fields")
	}
}
