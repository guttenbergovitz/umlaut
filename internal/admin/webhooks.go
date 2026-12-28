package admin

import (
	"net/http"

	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/webhook"
	"strconv"
)

// WithWebhooks attaches the read-only delivery history store (ADR 0035, ADR 0074).
func WithWebhooks(history webhook.HistoryStore) Option {
	return func(h *handler) { h.webhookHistory = history }
}

type webhooksView struct {
	Rows     []webhookDeliveryRow
	HasStore bool
}

type webhookDeliveryRow struct {
	When     string
	Name     string
	Event    string
	Status   string
	Attempts string
	Error    string
}

func (h *handler) webhooksPage(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r.Context())
	if !identity.Can(s.user, identity.PermUsersManage) {
		h.fail(w, r, "", errNotAllowed)
		return
	}
	v := webhooksView{HasStore: h.webhookHistory != nil}
	if h.webhookHistory != nil {
		rows, err := h.webhookHistory.RecentDeliveries(r.Context(), webhook.HistoryLimit)
		if err != nil {
			h.fail(w, r, "", err)
			return
		}
		for _, d := range rows {
			v.Rows = append(v.Rows, webhookDeliveryRow{
				When: d.At.UTC().Format("2006-01-02 15:04:05 UTC"), Name: d.Webhook, Event: d.Event,
				Status: d.Status, Attempts: strconv.Itoa(d.Attempts), Error: webhook.RedactError(d.LastError),
			})
		}
	}
	h.page(w, r, http.StatusOK, "Webhooks", "webhooks", webhooksBody(v))
}
