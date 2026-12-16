// Package cache 는 서버 메모리에 두는 상태를 관리한다.
package cache

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	diffservice "sqldelta/internal/service/diff-service"
)

const (
	compareTTL = time.Hour // 비교 결과 보관 시간
	compareMax = 20        // 최대 보관 개수. 넘으면 가장 오래된 것부터 지운다
)

// 비교 결과를 보관해 두고, DB 를 다시 읽지 않고 스크립트만 다시 만들 때 쓴다.
type Cache struct {
	mu       sync.Mutex
	compares map[string]*compareEntry
}

type compareEntry struct {
	out     *diffservice.Output
	created time.Time
}

func NewCache() *Cache {
	return &Cache{compares: map[string]*compareEntry{}}
}

// 결과를 저장하고 조회용 ID 를 돌려준다.
func (c *Cache) PutCompare(out *diffservice.Output) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)

	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.evictLocked(now)
	for len(c.compares) >= compareMax {
		oldest := ""
		for k, e := range c.compares {
			if oldest == "" || e.created.Before(c.compares[oldest].created) {
				oldest = k
			}
		}
		delete(c.compares, oldest)
	}
	c.compares[id] = &compareEntry{out: out, created: now}
	return id, nil
}

// 보관 기간이 지났거나 없으면 nil.
func (c *Cache) GetCompare(id string) *diffservice.Output {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evictLocked(time.Now())
	if e, ok := c.compares[id]; ok {
		return e.out
	}
	return nil
}

func (c *Cache) evictLocked(now time.Time) {
	for k, e := range c.compares {
		if now.Sub(e.created) > compareTTL {
			delete(c.compares, k)
		}
	}
}
