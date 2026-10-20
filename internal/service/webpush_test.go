package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"
	"golang.org/x/crypto/hkdf"

	"nexus/internal/domain/push"
)

// browser — то, что на клиенте делает PushManager.subscribe: пара ключей
// ECDH и секрет auth. С ними тест расшифровывает сообщение так же, как
// браузер, — проверяется не «запрос ушел», а «браузер его прочтет».
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return browser{key: key, auth: auth}
}

func (b browser) subscription(endpoint string) *push.Subscription {
	enc := base64.RawURLEncoding.EncodeToString
	return &push.Subscription{Endpoint: endpoint, P256dh: enc(b.key.PublicKey().Bytes()), Auth: enc(b.auth)}
}

// decrypt — RFC 8291 (aes128gcm) со стороны получателя.
func (b browser) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	salt, idLen := body[:16], int(body[20])
	serverPub, ciphertext := body[21:21+idLen], body[21+idLen:]

	pub, err := ecdh.P256().NewPublicKey(serverPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(pub)
	if err != nil {
		t.Fatal(err)
	}

	read := func(r io.Reader, n int) []byte {
		out := make([]byte, n)
		if _, err := io.ReadFull(r, out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	info := append(append([]byte("WebPush: info\x00"), b.key.PublicKey().Bytes()...), serverPub...)
	ikm := read(hkdf.New(sha256.New, shared, b.auth, info), 32)
	cek := read(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), 16)
	nonce := read(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), 12)

	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	// последняя запись: данные, разделитель 0x02 и нулевое дополнение
	plain = bytes.TrimRight(plain, "\x00")
	return plain[:len(plain)-1]
}

func TestWebPushSender(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t)

	var got *http.Request
	var gotBody []byte
	status := http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()

	sender := NewWebPushSender(pub, priv, "admin@example.com")
	msg := push.Message{Title: "Концерт", Body: "Через час в 19:00", URL: "/events/1", Tag: "event-1"}

	if err := sender.Send(context.Background(), b.subscription(srv.URL), msg); err != nil {
		t.Fatalf("Send() = %v", err)
	}

	if ce := got.Header.Get("Content-Encoding"); ce != "aes128gcm" {
		t.Errorf("Content-Encoding = %q", ce)
	}
	if ttl := got.Header.Get("TTL"); ttl != "21600" {
		t.Errorf("TTL = %q, want 21600", ttl)
	}
	if auth := got.Header.Get("Authorization"); !strings.HasPrefix(auth, "vapid t=") || !strings.Contains(auth, ", k="+pub) {
		t.Errorf("Authorization = %q", auth)
	}

	var decoded push.Message
	if err := json.Unmarshal(b.decrypt(t, gotBody), &decoded); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	if decoded != msg {
		t.Errorf("payload = %+v, want %+v", decoded, msg)
	}

	for _, code := range []int{http.StatusGone, http.StatusNotFound} {
		status = code
		if err := sender.Send(context.Background(), b.subscription(srv.URL), msg); !errors.Is(err, push.ErrGone) {
			t.Errorf("status %d: err = %v, want ErrGone", code, err)
		}
	}
	status = http.StatusTooManyRequests
	if err := sender.Send(context.Background(), b.subscription(srv.URL), msg); err == nil || errors.Is(err, push.ErrGone) {
		t.Errorf("status 429: err = %v, want a retryable error", err)
	}
}
