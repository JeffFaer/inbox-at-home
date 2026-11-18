package gmail

import (
	"context"
	"slices"

	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
)

func sync(ctx context.Context, svc gmailFilterService, filters []gmail.Filter) error {
	for i, f := range filters {
		filters[i] = mark(f)
	}

	existing, err := svc.List("me").Context(ctx).Do()
	if err != nil {
		return err
	}

	actions := calculateDelta(existing, filters)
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

type gmailFilterService interface {
	List(userId string) listCall
	Create(userId string, f *gmail.Filter) createCall
	Delete(userId, filterId string) deleteCall
}

type apiCall[Self apiCall[Self]] interface {
	Context(context.Context) Self
}

type listCall interface {
	apiCall[listCall]
	Do(opts ...googleapi.CallOption) ([]*gmail.Filter, error)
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

func (svc realGmailFilterService) List(userId string) listCall {
	return realListCall{svc.svc.List(userId)}
}

func (svc realGmailFilterService) Create(userId string, f *gmail.Filter) createCall {
	return realCreateCall{svc.svc.Create(userId, f)}
}

func (svc realGmailFilterService) Delete(userId, filterId string) deleteCall {
	return realDeleteCall{svc.svc.Delete(userId, filterId)}
}

type realListCall struct {
	call *gmail.UsersSettingsFiltersListCall
}

func (l realListCall) Context(ctx context.Context) listCall {
	return realListCall{l.call.Context(ctx)}
}

func (l realListCall) Do(opts ...googleapi.CallOption) ([]*gmail.Filter, error) {
	resp, err := l.call.Do(opts...)
	if err != nil {
		return nil, err
	}
	return resp.Filter, nil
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
