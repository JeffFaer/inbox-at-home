package gmail

import (
	"context"

	gmail "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
)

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
