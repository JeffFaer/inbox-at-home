package gmail

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/JeffFaer/inbox-at-home/bucket"
	"github.com/google/go-cmp/cmp"
	gmail "google.golang.org/api/gmail/v1"
)

func TestSync(t *testing.T) {
	for _, tc := range []struct {
		name         string
		existing     func(svc *fakeGmailService) []*gmail.Filter
		inboxFilters []bucket.Filter
		want         []*gmail.Filter
	}{
		{
			name: "Empty",
		},
		{
			name: "NoPreExisting",
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter1", LabelName: "filter1"},
				{Query: "subject:filter2", LabelName: "filter2"},
			},
			want: []*gmail.Filter{
				mark(filterBuilder{id: "autoid#0", query: "subject:filter1", label: "filter1"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter2", label: "filter2"}.build()),
			},
		},
		{
			name: "UnmarkedPreExisting",
			existing: func(*fakeGmailService) []*gmail.Filter {
				return []*gmail.Filter{filterBuilder{id: "filter1"}.build()}
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter3", LabelName: "filter3"},
			},
			want: []*gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "autoid#0", query: "subject:filter2", label: "filter2"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter3", label: "filter3"}.build()),
			},
		},
		{
			name: "MarkedPreExisting",
			existing: func(*fakeGmailService) []*gmail.Filter {
				return []*gmail.Filter{mark(filterBuilder{id: "filter1"}.build())}
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter3", LabelName: "filter3"},
			},
			want: []*gmail.Filter{
				mark(filterBuilder{id: "autoid#0", query: "subject:filter2", label: "filter2"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter3", label: "filter3"}.build()),
			},
		},
		{
			name: "MarkedAndUnmarkedPreExisting_ReplacesIncorrectMarked",
			existing: func(svc *fakeGmailService) []*gmail.Filter {
				return []*gmail.Filter{
					filterBuilder{id: "filter1"}.build(),
					mark(filterBuilder{id: "filter2"}.build()),
					filterBuilder{id: "filter3", label: "filter3"}.buildWithLabelID(svc),
				}
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter4", LabelName: "filter4"},
				{Query: "subject:filter5", LabelName: "filter5"},
			},
			want: []*gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				filterBuilder{id: "autoid#0", label: "filter3"}.build(),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter4", label: "filter4"}.build()),
				mark(filterBuilder{id: "autoid#2", query: "subject:filter5", label: "filter5"}.build()),
			},
		},
		{
			name: "MarkedAndUnmarkedPreExisting_PreservedCorrectMarked",
			existing: func(svc *fakeGmailService) []*gmail.Filter {
				return []*gmail.Filter{
					filterBuilder{id: "filter1"}.build(),
					mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.buildWithLabelID(svc)),
					filterBuilder{id: "filter3", label: "filter3"}.buildWithLabelID(svc),
				}
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter4", LabelName: "filter4"},
			},
			want: []*gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
				filterBuilder{id: "filter3", label: "filter3"}.build(),
				mark(filterBuilder{id: "autoid#0", query: "subject:filter4", label: "filter4"}.build()),
			},
		},
		{
			name: "MarkedPreExisting_PreservedCorrectMarked_DeletesAdditionalMarked",
			existing: func(svc *fakeGmailService) []*gmail.Filter {
				return []*gmail.Filter{
					mark(filterBuilder{id: "filter1", query: "subject:filter1", label: "filter1"}.buildWithLabelID(svc)),
					mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.buildWithLabelID(svc)),
					mark(filterBuilder{id: "filter3", query: "subject:filter3", label: "filter3"}.buildWithLabelID(svc)),
				}
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter1", LabelName: "filter1"},
				{Query: "subject:filter2", LabelName: "filter2"},
			},
			want: []*gmail.Filter{
				mark(filterBuilder{id: "filter1", query: "subject:filter1", label: "filter1"}.build()),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeGmailService{}
			if tc.existing != nil {
				svc.filters = tc.existing(svc)
			}

			if err := syncFilters(context.Background(), svc, tc.inboxFilters); err != nil {
				t.Errorf("syncFilters = %v", err)
			}

			labelLookup := new(labelLookup)
			for _, label := range svc.labels {
				labelLookup.put(label)
			}
			if diff := cmp.Diff(tc.want, convertLabelIDsToNames(svc.filters, labelLookup)); diff != "" {
				t.Errorf("Unexpected result (-want +got):\n%s", diff)
			}
		})
	}

}

type filterBuilder struct {
	id, query, label string
}

func (b filterBuilder) build() *gmail.Filter {
	return b.doBuild(func(s string) string { return s })
}

func (b filterBuilder) buildWithLabelID(svc *fakeGmailService) *gmail.Filter {
	return b.doBuild(svc.seedLabel)
}

func (b filterBuilder) doBuild(seedLabelName func(string) string) *gmail.Filter {
	ret := &gmail.Filter{
		Id: b.id,
	}
	if b.query != "" {
		ret.Criteria = &gmail.FilterCriteria{
			Query: b.query,
		}
	}
	if b.label != "" {
		ret.Action = &gmail.FilterAction{
			AddLabelIds: []string{seedLabelName(b.label)},
		}
	}
	return ret
}

func convertLabelIDsToNames(filters []*gmail.Filter, ll *labelLookup) []*gmail.Filter {
	for _, f := range filters {
		if f.Action == nil {
			continue
		}
		for j, id := range f.Action.AddLabelIds {
			if n := ll.name(id); n != "" {
				f.Action.AddLabelIds[j] = n
			}
		}
		for j, id := range f.Action.RemoveLabelIds {
			if n := ll.name(id); n != "" {
				f.Action.RemoveLabelIds[j] = n
			}
		}
	}
	return filters
}

type fakeGmailService struct {
	filters        []*gmail.Filter
	newFilterCount int

	labels        []*gmail.Label
	newLabelCount int
}

func (svc *fakeGmailService) ListFilters(context.Context, string) ([]*gmail.Filter, error) {
	ret := make([]*gmail.Filter, len(svc.filters))
	for i, f := range svc.filters {
		g := *f
		ret[i] = &g
	}
	return ret, nil
}

func (svc *fakeGmailService) CreateFilter(_ context.Context, _ string, f *gmail.Filter) error {
	if f.Action != nil && len(f.Action.AddLabelIds) > 1 {
		return fmt.Errorf("Gmail only allows for at most one label added per filter")
	}
	r := *f
	r.Id = fmt.Sprintf("autoid#%d", svc.newFilterCount)
	svc.newFilterCount++
	svc.filters = append(svc.filters, &r)
	return nil
}

func (svc *fakeGmailService) DeleteFilter(_ context.Context, _, filterID string) error {
	i := slices.IndexFunc(svc.filters, func(f *gmail.Filter) bool { return f.Id == filterID })
	if i < 0 {
		return fmt.Errorf("filter not found: %v", filterID)
	}
	svc.filters = slices.Delete(svc.filters, i, i+1)
	return nil
}

func (svc *fakeGmailService) ListLabels(context.Context, string) ([]*gmail.Label, error) {
	ret := make([]*gmail.Label, len(svc.labels))
	for i, l := range svc.labels {
		k := *l
		ret[i] = &k
	}
	return ret, nil
}

func (svc *fakeGmailService) CreateLabel(_ context.Context, _ string, label *gmail.Label) (*gmail.Label, error) {
	return svc.createLabel(label), nil
}

func (svc *fakeGmailService) createLabel(label *gmail.Label) *gmail.Label {
	ret := *label
	ret.Id = fmt.Sprintf("autoid#%d", svc.newLabelCount)
	svc.newLabelCount++
	svc.labels = append(svc.labels, &ret)
	return &ret
}

func (svc *fakeGmailService) seedLabel(labelName string) (labelID string) {
	for _, l := range svc.labels {
		if l.Name == labelName {
			return l.Id
		}
	}
	res := svc.createLabel(&gmail.Label{
		Name: labelName,
	})
	return res.Id
}
