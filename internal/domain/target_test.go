package domain

import "testing"

func TestParseTargetArg(t *testing.T) {
	cases := []struct {
		in    string
		kind  TargetKind
		value string
	}{
		{".md", KindExtension, "md"},
		{"md", KindExtension, "md"},
		{"public.json", KindUTI, "public.json"},
		{"net.daringfireball.markdown", KindUTI, "net.daringfireball.markdown"},
		{"https:", KindURLScheme, "https"},
		{"ircs:", KindURLScheme, "ircs"},
	}
	for _, c := range cases {
		got, err := ParseTargetArg(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if got.Kind != c.kind || got.Value != c.value {
			t.Errorf("%s => %v/%v, want %v/%v", c.in, got.Kind, got.Value, c.kind, c.value)
		}
		if !got.Valid() {
			t.Errorf("%s => invalid target", c.in)
		}
	}
}

func TestTargetValid(t *testing.T) {
	bad := []Target{
		{Kind: KindExtension, Value: ".md"},
		{Kind: KindExtension, Value: ""},
		{Kind: KindURLScheme, Value: "https://"},
		{Kind: TargetKind("bogus"), Value: "x"},
	}
	for _, b := range bad {
		if b.Valid() {
			t.Errorf("%v should be invalid", b)
		}
	}
}
