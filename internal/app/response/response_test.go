package response

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestEncodeChunkKeepsResultsAndFitsChunk(t *testing.T) {
	r := New()
	for i := 0; i < 8001; i++ {
		r.AddItem(ResponseItem{OldID: -9223372036854775808, NewID: -9223372036854775808})
	}
	if err := r.EncodeChunk(json.NewEncoder(failingWriter{}), 8000); err == nil || r.Len() != 8001 {
		t.Fatalf("failed write lost results: %v, remaining %d", err, r.Len())
	}
	var body bytes.Buffer
	if err := r.EncodeChunk(json.NewEncoder(&body), 8000); err != nil || body.Len() > 512*1024 || r.Len() != 1 {
		t.Fatalf("first batch size %d, remaining %d, error %v", body.Len(), r.Len(), err)
	}
	body.Reset()
	if err := r.EncodeChunk(json.NewEncoder(&body), 8000); err != nil || r.Len() != 0 {
		t.Fatalf("remaining %d, error %v", r.Len(), err)
	}
}
