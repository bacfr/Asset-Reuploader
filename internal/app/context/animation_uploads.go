package context

import "sync"

type animationUpload struct {
	done chan struct{}
	id   int64
	err  error
}

// AnimationUploads reuses identical animation bytes within one upload run.
// Failed attempts are removed so a later batch can try again.
type AnimationUploads struct {
	entries sync.Map
}

func (a *AnimationUploads) Upload(hash [32]byte, upload func() (int64, error)) (int64, error) {
	entry := &animationUpload{done: make(chan struct{})}
	if existing, loaded := a.entries.LoadOrStore(hash, entry); loaded {
		previous := existing.(*animationUpload)
		<-previous.done
		return previous.id, previous.err
	}
	entry.id, entry.err = upload()
	if entry.err != nil {
		a.entries.Delete(hash)
	}
	close(entry.done)
	return entry.id, entry.err
}
