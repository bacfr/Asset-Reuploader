package context

import (
	"errors"
	"testing"
)

func TestAnimationUploadsReuseSuccessAndAllowFailureRetry(t *testing.T) {
	var cache AnimationUploads
	hash := [32]byte{1}
	errOffline := errors.New("offline")
	if _, err := cache.Upload(hash, func() (int64, error) { return 0, errOffline }); !errors.Is(err, errOffline) {
		t.Fatal(err)
	}
	if id, err := cache.Upload(hash, func() (int64, error) { return 42, nil }); id != 42 || err != nil {
		t.Fatal(id, err)
	}
	if id, err := cache.Upload(hash, func() (int64, error) { t.Fatal("successful animation uploaded twice"); return 0, nil }); id != 42 || err != nil {
		t.Fatal(id, err)
	}
	if id, err := cache.Upload([32]byte{2}, func() (int64, error) { return 43, nil }); id != 43 || err != nil {
		t.Fatal(id, err)
	}
}
