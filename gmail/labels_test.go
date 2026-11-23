package gmail

import (
	"context"
	"testing"

	"github.com/JeffFaer/inbox-at-home/bucket"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	gmail "google.golang.org/api/gmail/v1"
)

func TestFetchOrCreateLabels(t *testing.T) {
	for _, tc := range []struct {
		name string
		seed []*gmail.Label
		in   []string
		want []*gmail.Label
	}{
		{
			name: "Empty",
		},
		{
			name: "AllNewLabels",
			in:   []string{"foo", "bar", "baz"},
			want: []*gmail.Label{
				labelBuilder{id: "autoid#0", name: bucket.InternalLabelPrefix, hidden: true}.build(),
				labelBuilder{id: "autoid#1", name: "foo"}.build(),
				labelBuilder{id: "autoid#2", name: "bar"}.build(),
				labelBuilder{id: "autoid#3", name: "baz"}.build(),
			},
		},
		{
			name: "SomeNewLabels",
			seed: []*gmail.Label{
				labelBuilder{id: "foo", name: "foo"}.build(),
				labelBuilder{id: "baz", name: "baz", hidden: true}.build(),
			},
			in: []string{"foo", "bar", "baz"},
			want: []*gmail.Label{
				labelBuilder{id: "foo", name: "foo"}.build(),
				labelBuilder{id: "baz", name: "baz", hidden: true}.build(),
				labelBuilder{id: "autoid#0", name: bucket.InternalLabelPrefix, hidden: true}.build(),
				labelBuilder{id: "autoid#1", name: "bar"}.build(),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeGmailService{labels: tc.seed}
			in := make([]bucket.Filter, len(tc.in))
			for i, n := range tc.in {
				in[i] = bucket.Filter{
					LabelName: n,
				}
			}
			gotLabelLookup, err := fetchOrCreateLabels(context.Background(), svc, in)
			if err != nil {
				t.Errorf("fetchOrCreateLabels(...) = _, %v", err)
			}

			if diff := cmp.Diff(tc.want, svc.labels, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Label diff (-want +got):\n%s", diff)
			}

			wantLabelLookup := new(labelLookup)
			for _, l := range tc.want {
				wantLabelLookup.put(l)
			}
			if gotLabelLookup == nil {
				gotLabelLookup = &labelLookup{}
			}

			if diff := cmp.Diff(wantLabelLookup, gotLabelLookup, cmp.AllowUnexported(labelLookup{}), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("fetchOrCreateLabels(...) labelLookup diff (-want +got):\n%s", diff)
			}
		})
	}
}

type labelBuilder struct {
	id, name string
	hidden   bool
}

func (b labelBuilder) build() *gmail.Label {
	ret := &gmail.Label{
		Id:   b.id,
		Name: b.name,
	}
	if b.hidden {
		ret.LabelListVisibility = "labelHide"
		ret.MessageListVisibility = "hide"
	}
	return ret
}
