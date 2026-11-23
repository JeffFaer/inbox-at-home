package gmail

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/JeffFaer/inbox-at-home/bucket"
	gmail "google.golang.org/api/gmail/v1"
)

func sync(ctx context.Context, svc gmailService, fs []bucket.Filter) error {
	filters := make([]gmail.Filter, len(fs))
	for i, f := range fs {
		filters[i] = mark(gmail.Filter{
			Criteria: &gmail.FilterCriteria{
				Query: f.Query,
			},
			Action: &gmail.FilterAction{
				AddLabelIds: []string{f.LabelName},
			},
		})
	}

	existing, err := svc.ListFilters(ctx, "me")
	if err != nil {
		return err
	}

	actions := calculateDelta(existing, filters)
	var creates int
	for _, a := range actions {
		if _, ok := a.(create); ok {
			creates++
		}
	}
	slog.InfoContext(ctx, "Syncing filters.", "count", creates)
	for _, a := range actions {
		if err := a.execute(ctx, svc, "me"); err != nil {
			return err
		}
	}

	return nil
}

func calculateDelta(existing []*gmail.Filter, inboxFilters []gmail.Filter) []apiAction {
	for len(existing) > 0 && len(inboxFilters) > 0 {
		if !marked(*existing[0]) {
			existing = existing[1:]
			continue
		}

		if equivalent(*existing[0], inboxFilters[0]) {
			existing = existing[1:]
			inboxFilters = inboxFilters[1:]
			continue
		}

		break
	}

	creates := make([]apiAction, len(inboxFilters))
	for i, f := range inboxFilters {
		creates[i] = create(f)
	}

	if len(existing) == 0 {
		return creates
	}

	deletes := make([]apiAction, len(existing))
	var others []apiAction
	for i, f := range existing {
		deletes[i] = delete(f.Id)
		if !marked(*f) {
			f.Id = ""
			others = append(others, create(*f))
		}
	}

	ret := deletes
	ret = append(ret, others...)
	ret = append(ret, creates...)
	return ret
}

var (
	markLabelName = bucket.InternalLabelName("mark")
	markTerm      = "-label:" + markLabelName
)

func mark(f gmail.Filter) gmail.Filter {
	if marked(f) {
		return f
	}
	ret := f
	if ret.Criteria == nil {
		ret.Criteria = &gmail.FilterCriteria{}
	}
	if len(ret.Criteria.Query) == 0 {
		ret.Criteria.Query = markTerm
	} else {
		ret.Criteria.Query = markTerm + " (" + ret.Criteria.Query + ")"
	}
	return ret
}

func marked(f gmail.Filter) bool {
	return f.Criteria != nil && strings.Contains(f.Criteria.Query, markTerm)
}

func equivalent(a, b gmail.Filter) bool {
	return true &&
		// keep-sorted start
		// intentionally omitted: a.Id == b.Id
		equivalentAction(a.Action, b.Action) &&
		equivalentCriteria(a.Criteria, b.Criteria)
	// keep-sorted end
}

func equivalentAction(a, b *gmail.FilterAction) bool {
	if a == nil && b == nil {
		return true
	}
	return a != nil && b != nil &&
		// keep-sorted start
		a.Forward == b.Forward &&
		slices.Equal(a.AddLabelIds, b.AddLabelIds) &&
		slices.Equal(a.RemoveLabelIds, b.RemoveLabelIds)
	// keep-sorted end
}

func equivalentCriteria(a, b *gmail.FilterCriteria) bool {
	if a == nil && b == nil {
		return true
	}
	return a != nil && b != nil &&
		// keep-sorted start
		a.ExcludeChats == b.ExcludeChats &&
		a.From == b.From &&
		a.HasAttachment == b.HasAttachment &&
		a.NegatedQuery == b.NegatedQuery &&
		a.Query == b.Query &&
		a.Size == b.Size &&
		a.SizeComparison == b.SizeComparison &&
		a.Subject == b.Subject &&
		a.To == b.To
	// keep-sorted end
}

type apiAction interface {
	execute(ctx context.Context, svc gmailService, userId string) error
}

type create gmail.Filter

func (c create) execute(ctx context.Context, svc gmailService, userId string) error {
	slog.InfoContext(ctx, "Creating filter.", "name", c.Action.AddLabelIds[0])
	f := gmail.Filter(c)
	return svc.CreateFilter(ctx, userId, &f)
}

type delete string

func (d delete) execute(ctx context.Context, svc gmailService, userId string) error {
	slog.InfoContext(ctx, "Deleting filter.", "name", string(d))
	return svc.DeleteFilter(ctx, userId, string(d))
}
