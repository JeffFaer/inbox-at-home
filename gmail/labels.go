package gmail

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/JeffFaer/go-stdlib-ext/morecmp"
	"github.com/JeffFaer/inbox-at-home/bucket"
	gmail "google.golang.org/api/gmail/v1"
)

type labelLookup struct {
	idByName map[string]string
	nameByID map[string]string
}

func (ll *labelLookup) put(l *gmail.Label) {
	if ll.idByName == nil {
		ll.idByName = make(map[string]string)
		ll.nameByID = make(map[string]string)
	}

	ll.idByName[l.Name] = l.Id
	ll.nameByID[l.Id] = l.Name
}

func (ll *labelLookup) name(labelID string) string {
	return ll.nameByID[labelID]
}

func (ll *labelLookup) id(labelName string) string {
	return ll.idByName[labelName]
}

func fetchOrCreateLabels(ctx context.Context, svc gmailService, filters []bucket.Filter) (*labelLookup, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	labelLookup := new(labelLookup)
	labelNames := make(map[string]int, len(filters)+1)
	labelNames[bucket.InternalLabelPrefix] = 0
	for i, f := range filters {
		labelNames[f.LabelName] = i + 1
	}

	labels, err := svc.ListLabels(ctx, "me")
	if err != nil {
		return nil, fmt.Errorf("unable to list labels: %w", err)
	}
	for _, l := range labels {
		if _, ok := labelNames[l.Name]; ok {
			labelLookup.put(l)
		}
	}

	var creates []string
	for k := range labelNames {
		if labelLookup.id(k) == "" {
			creates = append(creates, k)
		}
	}
	slices.SortFunc(creates, morecmp.Comparing(func(s string) int { return labelNames[s] }))

	if len(creates) > 0 {
		slog.InfoContext(ctx, "Creating labels.", "count", len(creates))
		for _, c := range creates {
			slog.InfoContext(ctx, "Creating label.", "name", c)
			label := &gmail.Label{
				Name: c,
			}
			if bucket.IsInternalLabelName(c) {
				label.LabelListVisibility = "labelHide"
				label.MessageListVisibility = "hide"
			}

			res, err := svc.CreateLabel(ctx, "me", label)
			if err != nil {
				return nil, fmt.Errorf("unable to create label %q: %w", c, err)
			}
			labelLookup.put(res)
		}
	}

	return labelLookup, nil
}
