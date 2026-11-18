package gmail

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
)

func TestSync(t *testing.T) {
	for _, tc := range []struct {
		name         string
		existing     []gmail.Filter
		inboxFilters []gmail.Filter
		want         []gmail.Filter
	}{
		{
			name: "Empty",
		},
		{
			name: "NoPreExisting",
			inboxFilters: []gmail.Filter{
				filterBuilder{query: "subject:filter1", label: "filter1"}.build(),
				filterBuilder{query: "subject:filter2", label: "filter2"}.build(),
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
			inboxFilters: []gmail.Filter{
				filterBuilder{query: "subject:filter2", label: "filter2"}.build(),
				filterBuilder{query: "subject:filter3", label: "filter3"}.build(),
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
			inboxFilters: []gmail.Filter{
				filterBuilder{query: "subject:filter2", label: "filter2"}.build(),
				filterBuilder{query: "subject:filter3", label: "filter3"}.build(),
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
			inboxFilters: []gmail.Filter{
				filterBuilder{query: "subject:filter4", label: "filter4"}.build(),
				filterBuilder{query: "subject:filter5", label: "filter5"}.build(),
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
			inboxFilters: []gmail.Filter{
				filterBuilder{query: "subject:filter2", label: "filter2"}.build(),
				filterBuilder{query: "subject:filter4", label: "filter4"}.build(),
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
				mark(filterBuilder{id: "filter1"}.build()),
				mark(filterBuilder{id: "filter2"}.build()),
				mark(filterBuilder{id: "filter3"}.build()),
			},
			inboxFilters: []gmail.Filter{
				filterBuilder{id: "filter1"}.build(),
				filterBuilder{id: "filter2"}.build(),
			},
			want: []gmail.Filter{
				mark(filterBuilder{id: "filter1"}.build()),
				mark(filterBuilder{id: "filter2"}.build()),
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeGmailFilterService{filters: tc.existing}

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

type fakeGmailFilterService struct {
	filters     []gmail.Filter
	createCount int
}

type fakeListCall struct {
	svc *fakeGmailFilterService
}

func (l fakeListCall) Context(context.Context) listCall {
	return l
}

func (l fakeListCall) Do(...googleapi.CallOption) ([]*gmail.Filter, error) {
	ret := make([]*gmail.Filter, len(l.svc.filters))
	for i, f := range l.svc.filters {
		ret[i] = &f
	}
	return ret, nil
}

type fakeCreateCall struct {
	svc *fakeGmailFilterService
	f   *gmail.Filter
}

func (c fakeCreateCall) Context(context.Context) createCall {
	return c
}

func (c fakeCreateCall) Do(...googleapi.CallOption) (*gmail.Filter, error) {
	f := *c.f
	f.Id = fmt.Sprintf("autoid#%d", c.svc.createCount)
	c.svc.createCount++
	c.svc.filters = append(c.svc.filters, f)
	return &f, nil
}

type fakeDeleteCall struct {
	svc      *fakeGmailFilterService
	filterId string
}

func (d fakeDeleteCall) Context(context.Context) deleteCall {
	return d
}

func (d fakeDeleteCall) Do(...googleapi.CallOption) error {
	i := slices.IndexFunc(d.svc.filters, func(f gmail.Filter) bool { return f.Id == d.filterId })
	if i < 0 {
		return fmt.Errorf("filter not found: %v", d.filterId)
	}
	d.svc.filters = slices.Delete(d.svc.filters, i, i+1)
	return nil
}

func (svc *fakeGmailFilterService) List(userId string) listCall {
	return fakeListCall{svc}
}

func (svc *fakeGmailFilterService) Create(userId string, f *gmail.Filter) createCall {
	return fakeCreateCall{svc, f}
}

func (svc *fakeGmailFilterService) Delete(userId, filterId string) deleteCall {
	return fakeDeleteCall{svc, filterId}
}
