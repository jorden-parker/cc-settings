package jsondoc

import (
	"encoding/json"
	"reflect"
	"testing"
)

func mustParseObject(t *testing.T, source string) *Object {
	t.Helper()
	object, err := ParseObject([]byte(source))
	if err != nil {
		t.Fatalf("ParseObject(%q): %v", source, err)
	}
	return object
}

func TestFormatKeepsKeyOrderAndNumberSpelling(t *testing.T) {
	source := "{\n  \"zeta\": 1.0,\n  \"alpha\": {\n    \"second\": [],\n    \"first\": {}\n  },\n  \"big\": 12345678901234567890,\n  \"list\": [\n    \"a\",\n    2,\n    null,\n    true\n  ]\n}\n"
	object := mustParseObject(t, source)
	if got := string(Format(object)); got != source {
		t.Fatalf("round trip changed the document:\n%s", got)
	}
}

func TestFormatDoesNotEscapeHTMLCharacters(t *testing.T) {
	object := mustParseObject(t, `{"command": "a && b > c <d> é"}`)
	want := "{\n  \"command\": \"a && b > c <d> é\"\n}\n"
	if got := string(Format(object)); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestParseObjectTreatsEmptyInputAsEmptyObject(t *testing.T) {
	object := mustParseObject(t, "  \n")
	if object.Len() != 0 {
		t.Fatalf("expected empty object, got %d keys", object.Len())
	}
}

func TestParseObjectRejectsNonObjectsAndTrailingData(t *testing.T) {
	for _, source := range []string{`[1]`, `{"a":1} {"b":2}`, `{"a":`} {
		if _, err := ParseObject([]byte(source)); err == nil {
			t.Errorf("ParseObject(%q) should fail", source)
		}
	}
}

func TestAssignAppendsNewKeysAndCreatesParents(t *testing.T) {
	object := mustParseObject(t, `{"model":"opus","permissions":{"allow":["Read"]}}`)
	if err := Assign(object, []string{"permissions", "defaultMode"}, "plan"); err != nil {
		t.Fatal(err)
	}
	if err := Assign(object, []string{"sandbox", "network", "allowedDomains"}, []any{"example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := Assign(object, []string{"model"}, "sonnet"); err != nil {
		t.Fatal(err)
	}
	want := `{"model":"sonnet","permissions":{"allow":["Read"],"defaultMode":"plan"},"sandbox":{"network":{"allowedDomains":["example.com"]}}}`
	if got := Compact(object); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestAssignRefusesToDescendIntoNonObject(t *testing.T) {
	object := mustParseObject(t, `{"model":"opus"}`)
	if err := Assign(object, []string{"model", "name"}, "x"); err == nil {
		t.Fatal("expected an error when a parent is not an object")
	}
}

func TestRemovePrunesParentsItEmptied(t *testing.T) {
	object := mustParseObject(t, `{"sandbox":{"network":{"allowedDomains":["a"]}},"keep":{}}`)
	if !Remove(object, []string{"sandbox", "network", "allowedDomains"}) {
		t.Fatal("expected Remove to report a removal")
	}
	if got := Compact(object); got != `{"keep":{}}` {
		t.Fatalf("got %s", got)
	}
	if Remove(object, []string{"missing", "key"}) {
		t.Fatal("removing a missing path should report false")
	}
}

func TestRemoveKeepsParentsThatStillHaveMembers(t *testing.T) {
	object := mustParseObject(t, `{"permissions":{"allow":["Read"],"deny":[]}}`)
	Remove(object, []string{"permissions", "deny"})
	if got := Compact(object); got != `{"permissions":{"allow":["Read"]}}` {
		t.Fatalf("got %s", got)
	}
}

func TestLookup(t *testing.T) {
	object := mustParseObject(t, `{"a":{"b":{"c":3}},"flag":false}`)
	value, found := Lookup(object, []string{"a", "b", "c"})
	if !found || value != json.Number("3") {
		t.Fatalf("got %v %v", value, found)
	}
	if value, found := Lookup(object, []string{"flag"}); !found || value != false {
		t.Fatalf("got %v %v", value, found)
	}
	if _, found := Lookup(object, []string{"a", "x"}); found {
		t.Fatal("missing path reported as found")
	}
	if _, found := Lookup(object, []string{"flag", "deeper"}); found {
		t.Fatal("path through a scalar reported as found")
	}
}

func TestEqualIgnoresObjectKeyOrder(t *testing.T) {
	left, _ := Parse([]byte(`{"a":[1,{"x":true,"y":null}],"b":"s"}`))
	right, _ := Parse([]byte(`{"b":"s","a":[1,{"y":null,"x":true}]}`))
	different, _ := Parse([]byte(`{"b":"s","a":[1,{"y":null,"x":false}]}`))
	if !Equal(left, right) {
		t.Fatal("expected equal")
	}
	if Equal(left, different) {
		t.Fatal("expected different")
	}
}

func TestCloneIsIndependent(t *testing.T) {
	original := mustParseObject(t, `{"list":["a"],"nested":{"k":1}}`)
	copied := Clone(original).(*Object)
	Assign(copied, []string{"nested", "k"}, json.Number("2"))
	list, _ := copied.Get("list")
	list.([]any)[0] = "changed"
	if got := Compact(original); got != `{"list":["a"],"nested":{"k":1}}` {
		t.Fatalf("original was modified: %s", got)
	}
}

func TestKeysReportsDocumentOrder(t *testing.T) {
	object := mustParseObject(t, `{"b":1,"a":2,"c":3}`)
	if got := object.Keys(); !reflect.DeepEqual(got, []string{"b", "a", "c"}) {
		t.Fatalf("got %v", got)
	}
}
