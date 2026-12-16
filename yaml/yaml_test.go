package yaml

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	yaml "go.yaml.in/yaml/v3"
)

type config struct {
	ClientID     string
	ClientSecret string
}

func TestUpdate(t *testing.T) {
	defaults := config{
		ClientID:     "foo",
		ClientSecret: "bar",
	}
	for _, tc := range []struct {
		name     string
		original string
		current  config
		want     string
	}{
		{
			name:    "Empty",
			current: defaults,
		},
		{
			name: "UnsettingDefaults",
			want: `
clientid: ""
clientsecret: ""
`,
		},
		{
			name: "ExplicitDefaults",
			original: `
clientid: ""
clientsecret: ""
`,
			current: defaults,
			want: `
clientid: "foo"
clientsecret: "bar"
`,
		},
		{
			name: "SingleUpdate",
			original: `
unknown_field: 1
# a comment
clientid: baz # another comment
another_unknown_field:
    - item1
    - item2
`,
			current: config{
				ClientID:     "abcd",
				ClientSecret: defaults.ClientSecret,
			},
			want: `
unknown_field: 1
# a comment
clientid: abcd # another comment
another_unknown_field:
    - item1
    - item2
`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			effectiveOriginal := defaults
			raw := new(yaml.Node)
			if err := Decode(strings.NewReader(tc.original), raw, &effectiveOriginal); err != nil {
				t.Fatalf("Decode: %v", err)
			}

			res, err := Update(raw, tc.current, defaults)
			if err != nil {
				t.Errorf("Update(...) = _, %v", err)
			}

			var got string
			if res != nil {
				b, err := yaml.Marshal(res)
				if err != nil {
					t.Errorf("yaml.Marshal(Update(...)) = %v", err)
				}
				got = string(b)
			}

			if diff := cmp.Diff(slices.Collect(strings.Lines(strings.TrimLeft(tc.want, "\n"))), slices.Collect(strings.Lines(string(got)))); diff != "" {
				t.Errorf("YAML diff (-want +got)\n%s", diff)
			}
		})
	}
}
