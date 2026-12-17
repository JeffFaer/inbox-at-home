package bucket

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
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

func TestFlatten(t *testing.T) {
	for _, tc := range []struct {
		name    string
		buckets []Bucket
		want    []Filter
	}{
		{
			name: "SimpleBucket",
			buckets: []Bucket{{
				Name:  "GitHub",
				Query: "from:github.com",
				Actions: Actions{
					MarkAsRead: true,
				},
			}},
			want: []Filter{
				{
					LabelName: "GitHub",
					Query:     "from:github.com",
					Actions: Actions{
						MarkAsRead: true,
					},
				},
			},
		},
		{
			name: "BucketWithChildren",
			buckets: []Bucket{{
				Name:  "GitHub",
				Query: "from:github.com",
				Actions: Actions{
					MarkAsRead: true,
				},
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
			want: []Filter{
				{
					LabelName: "zzz/inbox-at-home/GitHub",
					Query:     "from:github.com",
				},
				{
					LabelName: "GitHub/inbox-at-home",
					Query:     "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
				},
				{
					LabelName: "GitHub/tmux-vcs-sync",
					Query:     "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:GitHub/inbox-at-home",
				},
				{
					LabelName: "GitHub",
					Query:     "label:zzz/inbox-at-home/GitHub -label:GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
					Actions: Actions{
						MarkAsRead: true,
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
						Actions: Actions{
							MarkAsRead: true,
						},
					},
					{
						Name:  "tmux-vcs-sync",
						Query: "subject:tmux-vcs-sync OR subject:tvs",
					},
				},
			}},
			want: []Filter{
				{
					LabelName: "zzz/inbox-at-home/GitHub",
					Query:     "from:github.com",
				},
				{
					LabelName: "zzz/inbox-at-home/GitHub/inbox-at-home",
					Query:     "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
				},
				{
					LabelName: "GitHub/inbox-at-home/PRs",
					Query:     "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:PR)",
				},
				{
					LabelName: "GitHub/tmux-vcs-sync",
					Query:     "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:zzz/inbox-at-home/GitHub/inbox-at-home",
				},
				{
					LabelName: "GitHub",
					Query:     "label:zzz/inbox-at-home/GitHub -label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
				},
				{
					LabelName: "GitHub/inbox-at-home/Discussions",
					Query:     "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:Discussion) -label:GitHub/inbox-at-home/PRs",
				},
				{
					LabelName: "GitHub/inbox-at-home",
					Query:     "label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/inbox-at-home/PRs -label:GitHub/inbox-at-home/Discussions",
					Actions: Actions{
						MarkAsRead: true,
					},
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Flatten(tc.buckets)
			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("Flatten(...) diff (-want +got):\n%s", diff)
			}
		})
	}
}
