package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"nexus/pkg/validation"
)

func validDTO(t *testing.T) SubscribeDTO {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	enc := base64.RawURLEncoding.EncodeToString
	return SubscribeDTO{
		Endpoint: "https://fcm.googleapis.com/fcm/send/abc:def",
		P256dh:   enc(key.PublicKey().Bytes()),
		Auth:     enc(auth),
	}
}

func TestSubscribeDTOValidate(t *testing.T) {
	if err := validDTO(t).Validate(); err != nil {
		t.Fatalf("valid subscription rejected: %v", err)
	}

	tests := map[string]func(*SubscribeDTO){
		"http endpoint":  func(d *SubscribeDTO) { d.Endpoint = "http://push.example.com/x" },
		"short p256dh":   func(d *SubscribeDTO) { d.P256dh = d.P256dh[:40] },
		"not base64":     func(d *SubscribeDTO) { d.Auth = "!!!!" },
		"missing auth":   func(d *SubscribeDTO) { d.Auth = "" },
		"empty endpoint": func(d *SubscribeDTO) { d.Endpoint = "" },
	}
	for name, modify := range tests {
		d := validDTO(t)
		modify(&d)
		var fields validation.Errors
		if err := d.Validate(); !errors.As(err, &fields) {
			t.Errorf("%s: err = %v, want validation error", name, err)
		}
	}
}
