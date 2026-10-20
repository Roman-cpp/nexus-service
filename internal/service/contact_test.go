package service

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"

	"nexus/internal/domain/contact"
)

type fakeContactRepo struct {
	contact.Repository
	c *contact.Contact
}

func (r *fakeContactRepo) GetByID(_ context.Context, owner string, id contact.ContactID) (*contact.Contact, error) {
	if r.c == nil || r.c.OwnerID != owner || r.c.ID != id {
		return nil, contact.ErrNotFound
	}
	copy := *r.c
	return &copy, nil
}

func (r *fakeContactRepo) SetPhoto(_ context.Context, _ string, _ contact.ContactID, key *string, version int64) error {
	r.c.PhotoKey, r.c.PhotoVersion = key, version
	return nil
}

type fakeStorage struct{ objects map[string][]byte }

func (s *fakeStorage) Put(_ context.Context, path string, r io.Reader) error {
	b, _ := io.ReadAll(r)
	s.objects[path] = b
	return nil
}
func (s *fakeStorage) Get(context.Context, string) (io.ReadSeekCloser, error) { return nil, nil }
func (s *fakeStorage) Delete(_ context.Context, path string) error {
	delete(s.objects, path)
	return nil
}

func encodeImage(t *testing.T, format string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&buf, img)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSetPhoto(t *testing.T) {
	repo := &fakeContactRepo{c: &contact.Contact{ID: "c1", OwnerID: "u"}}
	storage := &fakeStorage{objects: map[string][]byte{}}
	svc := NewContactService(repo, nil, storage)
	tick := time.UnixMilli(1000)
	svc.now = func() time.Time { tick = tick.Add(time.Millisecond); return tick }

	c, err := svc.SetPhoto(context.Background(), "u", "c1", bytes.NewReader(encodeImage(t, "jpeg", 512, 512)))
	if err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	first := *c.PhotoKey
	if !strings.HasPrefix(first, "contacts/u/c1/") || !strings.HasSuffix(first, ".jpeg") {
		t.Errorf("key = %q", first)
	}

	// новое фото заменяет старое: старый объект удален, версия выросла
	c2, err := svc.SetPhoto(context.Background(), "u", "c1", bytes.NewReader(encodeImage(t, "png", 64, 64)))
	if err != nil {
		t.Fatalf("png: %v", err)
	}
	if _, left := storage.objects[first]; left {
		t.Error("old photo object must be deleted")
	}
	if c2.PhotoVersion <= c.PhotoVersion || len(storage.objects) != 1 {
		t.Errorf("version %d→%d, objects %d", c.PhotoVersion, c2.PhotoVersion, len(storage.objects))
	}

	for name, body := range map[string][]byte{
		"not an image": []byte("<svg onload=alert(1)>"),
		"too big side": encodeImage(t, "png", maxImageSide+1, 1),
		"too heavy":    bytes.Repeat([]byte{0xff}, maxImageBytes+10),
	} {
		if _, err := svc.SetPhoto(context.Background(), "u", "c1", bytes.NewReader(body)); !errors.Is(err, contact.ErrBadPhoto) {
			t.Errorf("%s: err = %v, want ErrBadPhoto", name, err)
		}
	}

	if _, err := svc.SetPhoto(context.Background(), "someone-else", "c1", bytes.NewReader(encodeImage(t, "jpeg", 8, 8))); !errors.Is(err, contact.ErrNotFound) {
		t.Errorf("foreign contact: err = %v", err)
	}
}
