package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"nexus/internal/domain/push"
)

// pushTTL — сколько push-сервис держит уведомление для выключенного
// устройства. Напоминание «через час», доставленное через сутки, хуже, чем
// никакое.
const pushTTL = 6 * 60 * 60

// WebPushSender шлет уведомления по протоколу Web Push с подписью VAPID.
type WebPushSender struct {
	publicKey  string
	privateKey string
	// subject — контакт для push-сервиса: email (без mailto:) или https-URL
	subject string
	client  *http.Client
}

func NewWebPushSender(publicKey, privateKey, subject string) *WebPushSender {
	return &WebPushSender{
		publicKey:  publicKey,
		privateKey: privateKey,
		subject:    subject,
		client:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (s *WebPushSender) Send(ctx context.Context, sub *push.Subscription, m push.Message) error {
	payload, err := json.Marshal(m)
	if err != nil {
		return err
	}

	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{
		HTTPClient:      s.client,
		Subscriber:      s.subject,
		VAPIDPublicKey:  s.publicKey,
		VAPIDPrivateKey: s.privateKey,
		TTL:             pushTTL,
		Urgency:         webpush.UrgencyHigh,
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// тело ответа push-сервиса — только для диагностики
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))

	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return push.ErrGone
	case resp.StatusCode >= 300:
		return fmt.Errorf("push service %d: %s", resp.StatusCode, body)
	}
	return nil
}
