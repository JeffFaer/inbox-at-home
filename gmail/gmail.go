package gmail

import (
	"context"
	"slices"

	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
)

func calculateDelta(existing, inboxFilters []gmail.Filter) []apiAction {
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
		creates[i] = create(f)
	}

	if len(existing) == 0 {
		return creates
	}

	deletes := make([]apiAction, len(existing))
	var others []apiAction
	for i, f := range existing {
		deletes[i] = delete(f.Id)
		if !marked(f) {
			f.Id = ""
			others = append(others, create(f))
		}
	}

	ret := deletes
	ret = append(ret, others...)
	ret = append(ret, creates...)
	return ret
}

func mark(f gmail.Filter) gmail.Filter {
	if marked(f) {
		return f
	}
	ret := f
	if ret.Action == nil {
		ret.Action = &gmail.FilterAction{}
	}
	ret.Action.AddLabelIds = append(ret.Action.AddLabelIds, "zzz/inbox-at-home/marked")
	return ret
}

func marked(f gmail.Filter) bool {
	return f.Action != nil && slices.Contains(f.Action.AddLabelIds, "zzz/inbox-at-home/marked")
}

func equivalent(a, b gmail.Filter) bool {
	return equivalentAction(a.Action, b.Action) && equivalentCriteria(a.Criteria, b.Criteria)
}

func equivalentAction(a, b *gmail.FilterAction) bool {
	if a == nil && b == nil {
		return true
	}
	return a != nil && b != nil &&
		// keep-sorted start
		slices.Equal(a.AddLabelIds, b.AddLabelIds) &&
		slices.Equal(a.RemoveLabelIds, b.RemoveLabelIds) &&
		a.Forward == b.Forward
	// keep-sorted end
}

func equivalentCriteria(a, b *gmail.FilterCriteria) bool {
	if a == nil && b == nil {
		return true
	}
	return a != nil && b != nil &&
		// keep-sorted start
		a.To == b.To &&
		a.From == b.From &&
		a.Subject == b.Subject &&
		a.Size == b.Size &&
		a.HasAttachment == b.HasAttachment &&
		a.ExcludeChats == b.ExcludeChats &&
		a.SizeComparison == b.SizeComparison &&
		a.Query == b.Query &&
		a.NegatedQuery == b.NegatedQuery
	// keep-sorted end
}

type gmailFilterService interface {
	Create(userId string, f *gmail.Filter) createCall
	Delete(userId, filterId string) deleteCall
}

type apiCall[Self apiCall[Self]] interface {
	Context(context.Context) Self
}

type createCall interface {
	apiCall[createCall]
	Do(opts ...googleapi.CallOption) (*gmail.Filter, error)
}

type deleteCall interface {
	apiCall[deleteCall]
	Do(opts ...googleapi.CallOption) error
}

type realGmailFilterService struct {
	svc *gmail.UsersSettingsFiltersService
}

func (svc realGmailFilterService) Create(userId string, f *gmail.Filter) createCall {
	return realCreateCall{svc.svc.Create(userId, f)}
}

func (svc realGmailFilterService) Delete(userId, filterId string) deleteCall {
	return realDeleteCall{svc.svc.Delete(userId, filterId)}
}

type realCreateCall struct {
	call *gmail.UsersSettingsFiltersCreateCall
}

func (c realCreateCall) Context(ctx context.Context) createCall {
	return realCreateCall{c.call.Context(ctx)}
}

func (c realCreateCall) Do(opts ...googleapi.CallOption) (*gmail.Filter, error) {
	return c.call.Do(opts...)
}

type realDeleteCall struct {
	call *gmail.UsersSettingsFiltersDeleteCall
}

func (d realDeleteCall) Context(ctx context.Context) deleteCall {
	return realDeleteCall{d.call.Context(ctx)}
}

func (d realDeleteCall) Do(opts ...googleapi.CallOption) error {
	return d.call.Do(opts...)
}

type apiAction interface {
	execute(ctx context.Context, svc gmailFilterService, userId string) error
}

type create gmail.Filter

func (c create) execute(ctx context.Context, svc gmailFilterService, userId string) error {
	f := gmail.Filter(c)
	_, err := svc.Create(userId, &f).Context(ctx).Do()
	return err
}

type delete string

func (d delete) execute(ctx context.Context, svc gmailFilterService, userId string) error {
	return svc.Delete(userId, string(d)).Context(ctx).Do()
}
