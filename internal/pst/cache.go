package pst

import (
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	chunkSize      = 1 << 20 // read 1 MB at a time so mechanical drives seek less
	chunksInMemory = 16
)

// cache keeps the most recently used chunks of the file in memory. It is safe for concurrent use.
type cache struct {
	r    io.ReaderAt
	size int64

	mu     sync.Mutex
	chunks map[int64]*chunk
	clock  int64
}

type chunk struct {
	once sync.Once
	used int64
	data []byte
	err  error
}

func newCache(r io.ReaderAt, size int64) *cache {
	return &cache{r: r, size: size, chunks: make(map[int64]*chunk, chunksInMemory+1)}
}

func (c *cache) chunk(n int64) ([]byte, error) {
	c.mu.Lock()
	c.clock++
	ch := c.chunks[n]
	if ch == nil {
		if len(c.chunks) >= chunksInMemory {
			oldest, at := int64(-1), int64(0)
			for k, v := range c.chunks {
				if oldest < 0 || v.used < at {
					oldest, at = k, v.used
				}
			}
			delete(c.chunks, oldest)
		}
		ch = &chunk{}
		c.chunks[n] = ch
	}
	ch.used = c.clock
	c.mu.Unlock()

	ch.once.Do(func() {
		off := n * chunkSize
		buf := make([]byte, min(chunkSize, c.size-off))
		if _, err := c.r.ReadAt(buf, off); err != nil && !errors.Is(err, io.EOF) {
			ch.err = &ReadError{Offset: off, Err: err}
			// Forget a failed read, so a drive that comes back can be read again.
			c.mu.Lock()
			if c.chunks[n] == ch {
				delete(c.chunks, n)
			}
			c.mu.Unlock()
			return
		}
		ch.data = buf
	})
	return ch.data, ch.err
}

// view returns n bytes at off. The result may share memory with the cache and must not be changed.
func (c *cache) view(off int64, n int) ([]byte, error) {
	if off < 0 || n < 0 || off > c.size-int64(n) {
		return nil, fmt.Errorf("%w: data at %d is outside the file", ErrDamaged, off)
	}
	first, start := off/chunkSize, int(off%chunkSize)
	data, err := c.chunk(first)
	if err != nil {
		return nil, err
	}
	if start+n <= len(data) {
		return data[start : start+n : start+n], nil
	}
	out := append(make([]byte, 0, n), data[start:]...)
	for len(out) < n {
		first++
		if data, err = c.chunk(first); err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, io.ErrUnexpectedEOF
		}
		out = append(out, data[:min(len(data), n-len(out))]...)
	}
	return out, nil
}
