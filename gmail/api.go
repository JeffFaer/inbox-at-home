package gmail

import (
	"context"

	gmail "google.golang.org/api/gmail/v1"
)

type gmailService interface {
	ListFilters(ctx context.Context, userId string) ([]*gmail.Filter, error)
	CreateFilter(ctx context.Context, userId string, f *gmail.Filter) error
	DeleteFilter(ctx context.Context, userId, filterId string) error
}

type realGmailService struct {
	svc *gmail.UsersSettingsFiltersService
}

func (svc realGmailService) ListFilters(ctx context.Context, userId string) ([]*gmail.Filter, error) {
	resp, err := svc.svc.List(userId).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return resp.Filter, nil
}

func (svc realGmailService) CreateFilter(ctx context.Context, userId string, f *gmail.Filter) error {
	_, err := svc.svc.Create(userId, f).Context(ctx).Do()
	return err
}

func (svc realGmailService) DeleteFilter(ctx context.Context, userId, filterId string) error {
	return svc.svc.Delete(userId, filterId).Context(ctx).Do()
}
