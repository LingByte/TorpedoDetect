package goofish

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPassportStartQR(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	qr, sess, err := passportStartQR(ctx)
	if err != nil {
		t.Fatalf("passportStartQR: %v", err)
	}
	if sess == nil || sess.t == "" || sess.ck == "" {
		t.Fatalf("missing t/ck: %+v", sess)
	}
	if !strings.HasPrefix(qr, "data:image/png;base64,") || len(qr) < 200 {
		t.Fatalf("bad qr image: len=%d prefix=%q", len(qr), qr[:min(40, len(qr))])
	}
}
