package main

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	gmail "google.golang.org/api/gmail/v1"
)

func TestParseDeps(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		want  []string
	}{
		{
			name:  "Empty",
			query: "",
			want:  nil,
		},
		{
			name:  "NoDeps",
			query: "subject:foo",
			want:  nil,
		},
		{
			name:  "SingleDep",
			query: "label:foo",
			want:  []string{"foo"},
		},
		{
			name:  "MultipleDeps",
			query: "label:foo label:bar",
			want:  []string{"foo", "bar"},
		},
		{
			name:  "ComplexQuery",
			query: "subjet:foo label:bar from:github.com label:baz",
			want:  []string{"bar", "baz"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, parseDeps(tc.query), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("parseDeps(%q) diff (-want +got):\n%s", tc.query, diff)
			}
		})
	}
}

func TestConvertBuckets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		buckets []Bucket
		want    []gmail.Filter
	}{
		{
			name: "SimpleBucket",
			buckets: []Bucket{{
				Name:  "GitHub",
				Query: "from:github.com",
			}},
			want: []gmail.Filter{
				{
					Criteria: &gmail.FilterCriteria{
						Query: "from:github.com",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub"},
					},
				},
			},
		},
		{
			name: "BucketWithChildren",
			buckets: []Bucket{{
				Name:  "GitHub",
				Query: "from:github.com",
				Buckets: []Bucket{
					{
						Name:  "inbox-at-home",
						Query: "subject:inbox-at-home",
					},
					{
						Name:  "tmux-vcs-sync",
						Query: "subject:tmux-vcs-sync OR subject:tvs",
					},
				},
			}},
			want: []gmail.Filter{
				{
					Criteria: &gmail.FilterCriteria{
						Query: "from:github.com",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"zzz/inbox-at-home/GitHub"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/inbox-at-home"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:GitHub/inbox-at-home",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/tmux-vcs-sync"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub -label:GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub"},
					},
				},
			},
		},
		{
			name: "BucketWithChildren_MultipleLayers",
			buckets: []Bucket{{
				Name:  "GitHub",
				Query: "from:github.com",
				Buckets: []Bucket{
					{
						Name:  "inbox-at-home",
						Query: "subject:inbox-at-home",
						Buckets: []Bucket{
							{
								Name:  "PRs",
								Query: "subject:PR",
							},
							{
								Name:  "Discussions",
								Query: "subject:Discussion",
							},
						},
					},
					{
						Name:  "tmux-vcs-sync",
						Query: "subject:tmux-vcs-sync OR subject:tvs",
					},
				},
			}},
			want: []gmail.Filter{
				{
					Criteria: &gmail.FilterCriteria{
						Query: "from:github.com",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"zzz/inbox-at-home/GitHub"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"zzz/inbox-at-home/GitHub/inbox-at-home"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:PR)",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/inbox-at-home/PRs"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:zzz/inbox-at-home/GitHub/inbox-at-home",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/tmux-vcs-sync"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub -label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:Discussion) -label:GitHub/inbox-at-home/PRs",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/inbox-at-home/Discussions"},
					},
				},
				{
					Criteria: &gmail.FilterCriteria{
						Query: "label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/inbox-at-home/PRs -label:GitHub/inbox-at-home/Discussions",
					},
					Action: &gmail.FilterAction{
						AddLabelIds: []string{"GitHub/inbox-at-home"},
					},
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := convertBuckets(tc.buckets)
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(filterAndDeps{}), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("convertBuckets(...) diff (-want +got):\n%s", diff)
			}
		})
	}
}
