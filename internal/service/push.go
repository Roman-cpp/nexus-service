package service

import (
	"context"
	"errors"
	"log"
	"time"

	"nexus/internal/domain/push"
)

// PushService — подписки устройств и рассылка на них. Без VAPID-ключей
// (sender nil) сервис выключен: подписки не принимаются, а клиент по
// Config прячет переключатель уведомлений.
type PushService struct {
	repo      push.Repository
	sender    push.Sender
	publicKey string
}

func NewPushService(repo push.Repository, sender push.Sender, publicKey string) *PushService {
	return &PushService{repo: repo, sender: sender, publicKey: publicKey}
}

func (s *PushService) Enabled() bool { return s.sender != nil }

// PublicKey — VAPID-ключ, с которым браузер заводит подписку.
func (s *PushService) PublicKey() string { return s.publicKey }

func (s *PushService) Subscribe(ctx context.Context, ownerID string, dto push.SubscribeDTO) error {
	if !s.Enabled() {
		return push.ErrDisabled
	}
	if err := dto.Validate(); err != nil {
		return err
	}
	return s.repo.Save(ctx, &push.Subscription{
		Endpoint:  dto.Endpoint,
		OwnerID:   ownerID,
		P256dh:    dto.P256dh,
		Auth:      dto.Auth,
		CreatedAt: time.Now().UTC(),
	})
}

// Unsubscribe идемпотентен: отписка уже отписанного устройства — не ошибка.
func (s *PushService) Unsubscribe(ctx context.Context, ownerID, endpoint string) error {
	return s.repo.Delete(ctx, ownerID, endpoint)
}

// SendToOwner шлет сообщение на все устройства пользователя и возвращает,
// на сколько оно ушло. Мертвые подписки удаляются по ходу; сбой одного
// устройства не мешает остальным.
func (s *PushService) SendToOwner(ctx context.Context, ownerID string, m push.Message) (int, error) {
	if !s.Enabled() {
		return 0, push.ErrDisabled
	}
	subs, err := s.repo.ListByOwner(ctx, ownerID)
	if err != nil {
		return 0, err
	}

	delivered := 0
	for _, sub := range subs {
		err := s.sender.Send(ctx, sub, m)
		switch {
		case err == nil:
			delivered++
		case errors.Is(err, push.ErrGone):
			if err := s.repo.DeleteGone(ctx, sub.Endpoint); err != nil {
				log.Printf("push: delete gone subscription owner_id=%s: %v", ownerID, err)
			}
		default:
			// endpoint в лог не пишем: это фактически адрес устройства
			log.Printf("push: send failed owner_id=%s: %v", ownerID, err)
		}
	}
	return delivered, nil
}

// SendTest — пробное уведомление: пользователь проверяет, что разрешение
// выдано и устройство подписано.
func (s *PushService) SendTest(ctx context.Context, ownerID string) (int, error) {
	return s.SendToOwner(ctx, ownerID, push.Message{
		Title: "Nexus",
		Body:  "Уведомления работают — напоминания о мероприятиях придут сюда.",
		URL:   "/events",
		Tag:   "test",
	})
}
