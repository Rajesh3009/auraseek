package storage

import (
	"bytes"
	"fmt"

	bolt "go.etcd.io/bbolt"
)

// SaveFavicon caches the raw bytes and MIME content-type of a domain favicon
func (s *Store) SaveFavicon(domain string, data []byte, contentType string) error {
	norm := NormalizeDomain(domain)
	if norm == "" || len(data) == 0 {
		return nil
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketFavicons)
		if b == nil {
			return fmt.Errorf("favicons bucket missing")
		}

		if contentType == "" {
			contentType = "image/x-icon"
		}
		// Format: [1 byte length of contentType][contentType][raw data]
		val := make([]byte, 1+len(contentType)+len(data))
		val[0] = byte(len(contentType))
		copy(val[1:1+len(contentType)], []byte(contentType))
		copy(val[1+len(contentType):], data)

		return b.Put([]byte(norm), val)
	})
}

// GetFavicon retrieves cached favicon data and MIME content-type for a domain
func (s *Store) GetFavicon(domain string) ([]byte, string, bool) {
	norm := NormalizeDomain(domain)
	if norm == "" {
		return nil, "", false
	}

	var data []byte
	var contentType string
	var found bool

	_ = s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketFavicons)
		if b == nil {
			return nil
		}
		v := b.Get([]byte(norm))
		if v == nil {
			return nil
		}
		if len(v) > 1 {
			typeLen := int(v[0])
			if len(v) >= 1+typeLen {
				contentType = string(v[1 : 1+typeLen])
				data = bytes.Clone(v[1+typeLen:])
				found = true
			}
		}
		return nil
	})

	return data, contentType, found
}
