package main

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

func TestConvertBucket(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bucket Bucket
		want   []filterAndDeps
	}{
		{
			name: "SimpleBucket",
			bucket: Bucket{
				Name:  "GitHub",
				Query: "from:github.com",
			},
			want: []filterAndDeps{
				{
					name:  "GitHub",
					query: "from:github.com",
				},
			},
		},
		{
			name: "BucketWithChildren",
			bucket: Bucket{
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
			},
			want: []filterAndDeps{
				{
					name:  "zzz/inbox-at-home/GitHub",
					query: "from:github.com",
				},
				{
					name:  "GitHub",
					query: "label:zzz/inbox-at-home/GitHub -label:GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
					deps:  []string{"zzz/inbox-at-home/GitHub", "GitHub/inbox-at-home", "GitHub/tmux-vcs-sync"},
				},
				{
					name:  "GitHub/inbox-at-home",
					query: "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
					deps:  []string{"zzz/inbox-at-home/GitHub"},
				},
				{
					name:  "GitHub/tmux-vcs-sync",
					query: "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:GitHub/inbox-at-home",
					deps:  []string{"zzz/inbox-at-home/GitHub", "GitHub/inbox-at-home"},
				},
			},
		},
		{
			name: "BucketWithChildren_MultipleLayers",
			bucket: Bucket{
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
			},
			want: []filterAndDeps{
				{
					name:  "zzz/inbox-at-home/GitHub",
					query: "from:github.com",
				},
				{
					name:  "GitHub",
					query: "label:zzz/inbox-at-home/GitHub -label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/tmux-vcs-sync",
					deps:  []string{"zzz/inbox-at-home/GitHub", "zzz/inbox-at-home/GitHub/inbox-at-home", "GitHub/tmux-vcs-sync"},
				},
				{
					name:  "zzz/inbox-at-home/GitHub/inbox-at-home",
					query: "label:zzz/inbox-at-home/GitHub (subject:inbox-at-home)",
					deps: []string{
						"zzz/inbox-at-home/GitHub",
					},
				},
				{
					name:  "GitHub/inbox-at-home",
					query: "label:zzz/inbox-at-home/GitHub/inbox-at-home -label:GitHub/inbox-at-home/PRs -label:GitHub/inbox-at-home/Discussions",
					deps: []string{
						"zzz/inbox-at-home/GitHub/inbox-at-home",
						"GitHub/inbox-at-home/PRs",
						"GitHub/inbox-at-home/Discussions",
					},
				},
				{
					name:  "GitHub/inbox-at-home/PRs",
					query: "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:PR)",
					deps:  []string{"zzz/inbox-at-home/GitHub/inbox-at-home"},
				},
				{
					name:  "GitHub/inbox-at-home/Discussions",
					query: "label:zzz/inbox-at-home/GitHub/inbox-at-home (subject:Discussion) -label:GitHub/inbox-at-home/PRs",
					deps: []string{
						"zzz/inbox-at-home/GitHub/inbox-at-home",
						"GitHub/inbox-at-home/PRs",
					},
				},
				{
					name:  "GitHub/tmux-vcs-sync",
					query: "label:zzz/inbox-at-home/GitHub (subject:tmux-vcs-sync OR subject:tvs) -label:zzz/inbox-at-home/GitHub/inbox-at-home",
					deps: []string{
						"zzz/inbox-at-home/GitHub",
						"zzz/inbox-at-home/GitHub/inbox-at-home",
					},
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, gotMore := convertBucket("", tc.bucket)
			gotMore = append([]filterAndDeps{got}, gotMore...)
			if diff := cmp.Diff(tc.want, gotMore, cmp.AllowUnexported(filterAndDeps{}), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("convertBucket(...) diff (-want +got):\n%s", diff)
			}
		})
	}
}
