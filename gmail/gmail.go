package gmail

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"github.com/JeffFaer/inbox-at-home/bucket"
	slogctx "github.com/veqryn/slog-context"
	gmail "google.golang.org/api/gmail/v1"
)

func Sync(ctx context.Context, svc *gmail.Service, fs []bucket.Filter) error {
	return syncFilters(ctx, realGmailService{svc}, fs)
}

func syncFilters(ctx context.Context, svc gmailService, fs []bucket.Filter) error {
	slog.InfoContext(ctx, "Checking labels...")
	labelLookup, err := fetchOrCreateLabels(ctx, svc, fs)
	if err != nil {
		return fmt.Errorf("unable to fetch or create labels: %w", err)
	}
	filters := convertFilters(fs, labelLookup)

	slog.InfoContext(ctx, "Checking filters...")
	existing, err := svc.ListFilters(ctx, "me")
	if err != nil {
		return err
	}

	actions := calculateDelta(labelLookup, existing, filters)
	if len(actions) == 0 {
		slog.InfoContext(ctx, "Nothing to do!")
		return nil
	}
	slog.InfoContext(ctx, "Syncing filters.", "actions", len(actions))
	for i, a := range actions {
		ctx := slogctx.Prepend(ctx, "action", i+1)
		if err := a.execute(ctx, svc, "me"); err != nil {
			return err
		}
	}

	return nil
}

func convertFilters(filters []bucket.Filter, ll *labelLookup) []*gmail.Filter {
	ret := make([]*gmail.Filter, len(filters))
	for i, f := range filters {
		gf := &gmail.Filter{
			Criteria: &gmail.FilterCriteria{
				Query: f.Query,
			},
			Action: &gmail.FilterAction{
				AddLabelIds: []string{ll.id(f.LabelName)},
			},
		}
		if f.Actions.Archive {
			gf.Action.RemoveLabelIds = append(gf.Action.RemoveLabelIds, string(inboxLabelID))
		}
		if f.Actions.MarkAsRead {
			gf.Action.RemoveLabelIds = append(gf.Action.RemoveLabelIds, string(unreadLabelID))
		}
		ret[i] = mark(gf)
	}
	return ret
}

func calculateDelta(labelLookup *labelLookup, existing []*gmail.Filter, inboxFilters []*gmail.Filter) []apiAction {
	for len(existing) > 0 && len(inboxFilters) > 0 {
		if !marked(existing[0]) {
			existing = existing[1:]
			continue
		}

		if equivalent(existing[0], inboxFilters[0]) {
			existing = existing[1:]
			inboxFilters = inboxFilters[1:]
			continue
		}

		break
	}

	creates := make([]apiAction, len(inboxFilters))
	for i, f := range inboxFilters {
		creates[i] = create{labelName: labelLookup.name(f.Action.AddLabelIds[0]), f: f}
	}

	if len(existing) == 0 {
		return creates
	}

	deletes := make([]apiAction, len(existing))
	var others []apiAction
	for i, f := range existing {
		labelID := firstRelevantLabelID(f)
		labelName := f.Id
		if labelID != "" {
			if n := labelLookup.name(labelID); n != "" {
				labelName = n
			}
		}
		deletes[i] = delete{labelName: labelName, id: f.Id}
		if !marked(f) {
			f.Id = ""
			others = append(others, create{labelName: labelName, f: f})
		}
	}

	ret := deletes
	ret = append(ret, others...)
	ret = append(ret, creates...)
	return ret
}

func firstRelevantLabelID(f *gmail.Filter) string {
	if f.Action == nil {
		return ""
	}

	for _, id := range f.Action.AddLabelIds {
		if !systemLabelIDs[systemLabelID(id)] {
			return id
		}
	}
	for _, id := range f.Action.RemoveLabelIds {
		if !systemLabelIDs[systemLabelID(id)] {
			return id
		}
	}
	return ""
}

var (
	markLabelName = bucket.InternalLabelName("mark")
	markTerm      = "-label:" + markLabelName
)

func mark(f *gmail.Filter) *gmail.Filter {
	if marked(f) {
		return f
	}
	if f.Criteria == nil {
		f.Criteria = &gmail.FilterCriteria{}
	}
	if len(f.Criteria.Query) == 0 {
		f.Criteria.Query = markTerm
	} else {
		f.Criteria.Query = markTerm + " (" + f.Criteria.Query + ")"
	}
	return f
}

func marked(f *gmail.Filter) bool {
	return f != nil && f.Criteria != nil && strings.Contains(f.Criteria.Query, markTerm)
}

func equivalent(a, b *gmail.Filter) bool {
	if a == nil && b == nil {
		return true
	}
	return a != nil && b != nil &&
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
		setEqual(a.AddLabelIds, b.AddLabelIds) &&
		setEqual(a.RemoveLabelIds, b.RemoveLabelIds)
	// keep-sorted end
}

func setEqual[T comparable](a, b []T) bool {
	x := make(map[T]struct{}, len(a))
	y := make(map[T]struct{}, len(b))
	for _, v := range a {
		x[v] = struct{}{}
	}
	for _, v := range b {
		y[v] = struct{}{}
	}
	return maps.Equal(x, y)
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

type create struct {
	labelName string
	f         *gmail.Filter
}

func (c create) execute(ctx context.Context, svc gmailService, userId string) error {
	slog.InfoContext(ctx, "Creating filter.", "name", c.labelName)
	return svc.CreateFilter(ctx, userId, c.f)
}

type delete struct {
	labelName string
	id        string
}

func (d delete) execute(ctx context.Context, svc gmailService, userId string) error {
	slog.InfoContext(ctx, "Deleting filter.", "name", d.labelName)
	return svc.DeleteFilter(ctx, userId, d.id)
}
