// Package push — Web Push: подписки устройств пользователя и уведомления на
// них. Подписку выдает браузер (PushManager.subscribe), сервис хранит ее и
// шлет на endpoint зашифрованное сообщение (RFC 8291) с подписью VAPID.
package push

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
	"time"

	"nexus/pkg/validation"
)

var (
	// ErrDisabled — у сервиса нет VAPID-ключей: подписываться некуда.
	ErrDisabled = errors.New("push: disabled")
	// ErrGone — push-сервис ответил, что подписки больше нет (404/410):
	// пользователь отозвал разрешение или удалил браузер.
	ErrGone = errors.New("push: subscription gone")
)

// Subscription — подписка одного браузера. Endpoint — адрес у push-сервиса
// (FCM, Mozilla, Apple), P256dh и Auth — ключи шифрования из
// PushSubscription.getKey, base64url.
type Subscription struct {
	Endpoint  string
	OwnerID   string
	P256dh    string
	Auth      string
	CreatedAt time.Time
}

// Message — содержимое уведомления. Сервис-воркер на клиенте показывает
// Title и Body, по клику открывает URL; Tag схлопывает повторы одного
// напоминания в одно уведомление.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

type SubscribeDTO struct {
	Endpoint string `field:"endpoint" validate:"required,max=2000,url"`
	P256dh   string `field:"keys.p256dh" validate:"required,max=200"`
	Auth     string `field:"keys.auth" validate:"required,max=100"`
}

// Validate проверяет подписку до сохранения: с битыми ключами шифрование
// упадет только в момент отправки, и пользователь так и не узнает, почему
// уведомлений нет.
func (d SubscribeDTO) Validate() error {
	if err := validation.Struct(d); err != nil {
		return err
	}

	var errs validation.Errors
	// push-сервисы принимают только https; http-адрес — подделка или ошибка
	if u, err := url.Parse(d.Endpoint); err != nil || u.Scheme != "https" || u.Host == "" {
		errs = append(errs, validation.New("endpoint", "Ожидается https-адрес push-сервиса")...)
	}
	// p256dh — несжатая точка P-256 (65 байт), auth — 16 байт секрета
	if n := decodedLen(d.P256dh); n != 65 {
		errs = append(errs, validation.New("keys.p256dh", "Некорректный ключ p256dh")...)
	}
	if n := decodedLen(d.Auth); n != 16 {
		errs = append(errs, validation.New("keys.auth", "Некорректный ключ auth")...)
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// decodedLen — длина base64url-строки после декодирования, -1 — не base64.
// Браузеры отдают ключи без «=», но кто-то мог и дополнить.
func decodedLen(s string) int {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return -1
	}
	return len(b)
}

type Repository interface {
	// Save заводит подписку или перезаписывает существующую с тем же
	// endpoint — в том числе ее владельца.
	Save(ctx context.Context, s *Subscription) error
	// Delete удаляет подписку владельца; чужую или отсутствующую — молча.
	Delete(ctx context.Context, ownerID, endpoint string) error
	// DeleteGone удаляет подписку, которую push-сервис объявил мертвой.
	DeleteGone(ctx context.Context, endpoint string) error
	ListByOwner(ctx context.Context, ownerID string) ([]*Subscription, error)
}

// Sender доставляет одно сообщение на одну подписку. ErrGone — подписки
// больше нет, ее пора удалить.
type Sender interface {
	Send(ctx context.Context, s *Subscription, m Message) error
}
