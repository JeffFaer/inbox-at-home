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
		existing     []gmail.Filter
		inboxFilters []bucket.Filter
		want         []gmail.Filter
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
			want: []gmail.Filter{
				mark(filterBuilder{id: "autoid#0", query: "subject:filter1", label: "filter1"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter2", label: "filter2"}.build()),
			},
		},
		{
			name: "UnmarkedPreExisting",
			existing: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter3", LabelName: "filter3"},
			},
			want: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "autoid#0", query: "subject:filter2", label: "filter2"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter3", label: "filter3"}.build()),
			},
		},
		{
			name: "MarkedPreExisting",
			existing: []gmail.Filter{
				mark(filterBuilder{id: "filter1"}.build()),
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter3", LabelName: "filter3"},
			},
			want: []gmail.Filter{
				mark(filterBuilder{id: "autoid#0", query: "subject:filter2", label: "filter2"}.build()),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter3", label: "filter3"}.build()),
			},
		},
		{
			name: "MarkedAndUnmarkedPreExisting_ReplacesIncorrectMarked",
			existing: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "filter2"}.build()),
				filterBuilder{id: "filter3", label: "filter3"}.build(),
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter4", LabelName: "filter4"},
				{Query: "subject:filter5", LabelName: "filter5"},
			},
			want: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				filterBuilder{id: "autoid#0", label: "filter3"}.build(),
				mark(filterBuilder{id: "autoid#1", query: "subject:filter4", label: "filter4"}.build()),
				mark(filterBuilder{id: "autoid#2", query: "subject:filter5", label: "filter5"}.build()),
			},
		},
		{
			name: "MarkedAndUnmarkedPreExisting_PreservedCorrectMarked",
			existing: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
				filterBuilder{id: "filter3", label: "filter3"}.build(),
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter2", LabelName: "filter2"},
				{Query: "subject:filter4", LabelName: "filter4"},
			},
			want: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
				filterBuilder{id: "filter3", label: "filter3"}.build(),
				mark(filterBuilder{id: "autoid#0", query: "subject:filter4", label: "filter4"}.build()),
			},
		},
		{
			name: "MarkedPreExisting_PreservedCorrectMarked_DeletesAdditionalMarked",
			existing: []gmail.Filter{
				mark(filterBuilder{id: "filter1", query: "subject:filter1", label: "filter1"}.build()),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
				mark(filterBuilder{id: "filter3", query: "subject:filter3", label: "filter3"}.build()),
			},
			inboxFilters: []bucket.Filter{
				{Query: "subject:filter1", LabelName: "filter1"},
				{Query: "subject:filter2", LabelName: "filter2"},
			},
			want: []gmail.Filter{
				mark(filterBuilder{id: "filter1", query: "subject:filter1", label: "filter1"}.build()),
				mark(filterBuilder{id: "filter2", query: "subject:filter2", label: "filter2"}.build()),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeGmailService{filters: tc.existing}

			if err := sync(context.Background(), svc, tc.inboxFilters); err != nil {
				t.Errorf("sync = %v", err)
			}

			if diff := cmp.Diff(tc.want, svc.filters); diff != "" {
				t.Errorf("Unexpected result (-want +got):\n%s", diff)
			}
		})
	}

}

type filterBuilder struct {
	id, query, label string
}

func (b filterBuilder) build() gmail.Filter {
	ret := gmail.Filter{
		Id: b.id,
	}
	if b.query != "" {
		ret.Criteria = &gmail.FilterCriteria{
			Query: b.query,
		}
	}
	if b.label != "" {
		ret.Action = &gmail.FilterAction{
			AddLabelIds: []string{b.label},
		}
	}
	return ret
}

type fakeGmailService struct {
	filters     []gmail.Filter
	createCount int
}

func (svc *fakeGmailService) ListFilters(_ context.Context, userId string) ([]*gmail.Filter, error) {
	ret := make([]*gmail.Filter, len(svc.filters))
	for i, f := range svc.filters {
		ret[i] = &f
	}
	return ret, nil
}

func (svc *fakeGmailService) CreateFilter(_ context.Context, userId string, f *gmail.Filter) error {
	r := *f
	r.Id = fmt.Sprintf("autoid#%d", svc.createCount)
	svc.createCount++
	svc.filters = append(svc.filters, r)
	return nil
}

func (svc *fakeGmailService) DeleteFilter(_ context.Context, userId, filterId string) error {
	i := slices.IndexFunc(svc.filters, func(f gmail.Filter) bool { return f.Id == filterId })
	if i < 0 {
		return fmt.Errorf("filter not found: %v", filterId)
	}
	svc.filters = slices.Delete(svc.filters, i, i+1)
	return nil
}
