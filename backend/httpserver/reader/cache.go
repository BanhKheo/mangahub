package reader

import (
	"container/list"
	"sync"
)

// imageCache keeps recently served images in memory, up to max bytes,
// dropping the least recently used first.
type imageCache struct {
	mu    sync.Mutex
	max   int
	size  int
	order *list.List // front = most recently used
	items map[string]*list.Element
}

type cachedImage struct {
	key         string
	data        []byte
	contentType string
}

func newImageCache(max int) *imageCache {
	return &imageCache{max: max, order: list.New(), items: map[string]*list.Element{}}
}

func (c *imageCache) get(key string) (cachedImage, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return cachedImage{}, false
	}
	c.order.MoveToFront(el)
	return el.Value.(cachedImage), true
}

func (c *imageCache) put(key string, data []byte, contentType string) {
	if len(data) > c.max/4 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.size -= len(el.Value.(cachedImage).data)
		c.order.Remove(el)
	}
	c.items[key] = c.order.PushFront(cachedImage{key: key, data: data, contentType: contentType})
	c.size += len(data)
	for c.size > c.max {
		last := c.order.Back()
		img := last.Value.(cachedImage)
		c.order.Remove(last)
		delete(c.items, img.key)
		c.size -= len(img.data)
	}
}
