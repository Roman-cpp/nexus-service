package handler

import (
	"errors"
	"net/http"

	"nexus/internal/domain/push"
	ownermw "nexus/internal/middleware"
	"nexus/internal/service"
	"nexus/pkg/httputil"
)

type PushHandler struct {
	svc *service.PushService
}

func NewPushHandler(svc *service.PushService) *PushHandler {
	return &PushHandler{svc: svc}
}

// Config — включены ли уведомления и с каким ключом подписываться. Клиент
// без enabled прячет переключатель уведомлений целиком.
func (h *PushHandler) Config(w http.ResponseWriter, r *http.Request) {
	httputil.WriteData(w, http.StatusOK, map[string]any{
		"enabled":    h.svc.Enabled(),
		"public_key": h.svc.PublicKey(),
	})
}

// subscriptionBody — ровно то, что отдает PushSubscription.toJSON() в
// браузере, поэтому клиент шлет его как есть.
type subscriptionBody struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Subscribe — PUT: повторная подписка того же браузера ничего не плодит.
func (h *PushHandler) Subscribe(w http.ResponseWriter, r *http.Request) {
	var body subscriptionBody
	if err := decodeJSON(w, r, &body); err != nil {
		pushError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Subscribe(r.Context(), ownerID, push.SubscribeDTO{
		Endpoint: body.Endpoint,
		P256dh:   body.Keys.P256dh,
		Auth:     body.Keys.Auth,
	}); err != nil {
		pushError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Unsubscribe — endpoint в теле: в query он не помещается в разумную длину
// и оседал бы в access-логах.
func (h *PushHandler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		pushError(w, err)
		return
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Unsubscribe(r.Context(), ownerID, body.Endpoint); err != nil {
		pushError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Test шлет пробное уведомление на все устройства пользователя.
func (h *PushHandler) Test(w http.ResponseWriter, r *http.Request) {
	ownerID, _ := ownermw.OwnerID(r.Context())
	n, err := h.svc.SendTest(r.Context(), ownerID)
	if err != nil {
		pushError(w, err)
		return
	}

	httputil.WriteData(w, http.StatusOK, map[string]int{"delivered": n})
}

func pushError(w http.ResponseWriter, err error) {
	if errors.Is(err, push.ErrDisabled) {
		httputil.WriteError(w, http.StatusServiceUnavailable, httputil.CodePushDisabled,
			"Уведомления на сервере не настроены")
		return
	}
	writeCommonError(w, err)
}
