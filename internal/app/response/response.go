package response

import (
	"encoding/json"
	"sync"
)

type ResponseItem struct {
	OldID int64 `json:"oldId"`
	NewID int64 `json:"newId"`
}

type Response struct {
	cache       []ResponseItem
	mutex       sync.RWMutex
	onItemAdded func(i ResponseItem)
}

func New(onItemAdded ...func(i ResponseItem)) *Response {
	var callback func(i ResponseItem)
	if len(onItemAdded) > 0 {
		callback = onItemAdded[0]
	}

	return &Response{
		cache:       make([]ResponseItem, 0),
		onItemAdded: callback,
	}
}

func (r *Response) AddItem(i ResponseItem) {
	r.mutex.Lock()

	r.cache = append(r.cache, i)
	r.mutex.Unlock()

	if r.onItemAdded != nil {
		r.onItemAdded(i)
	}
}

func (r *Response) Clear() {
	r.mutex.Lock()
	r.cache = make([]ResponseItem, 0)
	r.mutex.Unlock()
}

// EncodeChunk removes results only after they have been written successfully.
func (r *Response) EncodeChunk(e *json.Encoder, limit int) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	n := min(limit, len(r.cache))
	if err := e.Encode(r.cache[:n]); err != nil {
		return err
	}
	r.cache = r.cache[n:]
	return nil
}

func (r *Response) Len() int {
	r.mutex.RLock()
	defer r.mutex.RUnlock()
	return len(r.cache)
}
