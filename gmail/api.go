package gmail

import (
	"context"

	gmail "google.golang.org/api/gmail/v1"
)

var Scopes = []string{
	gmail.GmailSettingsFiltersScope,
	gmail.GmailLabelsReadonlyScope,
	gmail.GmailLabelsCreateScope,
}

type systemLabelID string

const (
	inboxLabelID      systemLabelID = "INBOX"
	unreadLabelID                   = "UNREAD"
	starredLabelID                  = "STARRED"
	importantLabelID                = "IMPORTANT"
	trashLabelID                    = "TRASH"
	spamLabelID                     = "SPAM"
	personalLabelID                 = "CATEGORY_PERSONAL"
	socialLabelID                   = "CATEGORY_SOCIAL"
	promotionsLabelID               = "CATEGORY_PROMOTIONS"
	updatesLabelID                  = "CATEGORY_UPDATES"
	forumsLabelID                   = "CATEGORY_FORUMS"
)

var systemLabelIDs = map[systemLabelID]bool{
	inboxLabelID:      true,
	unreadLabelID:     true,
	starredLabelID:    true,
	importantLabelID:  true,
	trashLabelID:      true,
	spamLabelID:       true,
	personalLabelID:   true,
	socialLabelID:     true,
	promotionsLabelID: true,
	updatesLabelID:    true,
	forumsLabelID:     true,
}

type gmailService interface {
	ListFilters(ctx context.Context, userID string) ([]*gmail.Filter, error)
	CreateFilter(ctx context.Context, userID string, f *gmail.Filter) error
	DeleteFilter(ctx context.Context, userID, filterID string) error

	ListLabels(ctx context.Context, userID string) ([]*gmail.Label, error)
	CreateLabel(ctx context.Context, userID string, l *gmail.Label) (*gmail.Label, error)
}

type realGmailService struct {
	svc *gmail.Service
}

func (svc realGmailService) ListFilters(ctx context.Context, userID string) ([]*gmail.Filter, error) {
	resp, err := svc.svc.Users.Settings.Filters.List(userID).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return resp.Filter, nil
}

func (svc realGmailService) CreateFilter(ctx context.Context, userID string, f *gmail.Filter) error {
	_, err := svc.svc.Users.Settings.Filters.Create(userID, f).Context(ctx).Do()
	return err
}

func (svc realGmailService) DeleteFilter(ctx context.Context, userID, filterID string) error {
	return svc.svc.Users.Settings.Filters.Delete(userID, filterID).Context(ctx).Do()
}

func (svc realGmailService) ListLabels(ctx context.Context, userID string) ([]*gmail.Label, error) {
	resp, err := svc.svc.Users.Labels.List(userID).Context(ctx).Do()
	if err != nil {
		return nil, err
	}
	return resp.Labels, nil
}

func (svc realGmailService) CreateLabel(ctx context.Context, userID string, l *gmail.Label) (*gmail.Label, error) {
	return svc.svc.Users.Labels.Create(userID, l).Context(ctx).Do()
}
