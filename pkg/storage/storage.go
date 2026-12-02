// Copyright (c) 2026 lingbyte. All rights reserved.

// Package storage wraps object storage as a package-level singleton.
package storage

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/stores"
	"github.com/LingByte/TorpedoDetect/pkg/common/stores/kodo"
	"github.com/LingByte/TorpedoDetect/pkg/common/stores/local"
)

// Options configures the global object storage backend.
type Options struct {
	Driver        string // local | kodo | qiniu
	Root          string // local root dir or cloud bucket
	Region        string
	Endpoint      string
	AccessKey     string
	SecretKey     string
	PublicURLBase string
	MaxFileSize   int64
	Private       bool
}

// Package-level singleton.
var (
	// Store is the active object storage instance. nil until Init() is called.
	Store stores.Store

	// MaxFileSize is the maximum file size in bytes (0 = unlimited).
	MaxFileSize int64

	// PublicURLBase is the public access base URL (empty = use Store.PublicURL() default).
	PublicURLBase string

	// PrivateBucket indicates downloads require signed URLs.
	PrivateBucket bool
)

// Init initializes the object storage singleton.
func Init(driver, root, region, endpoint, accessKey, secretKey, publicURLBase string, maxFileSize int64) error {
	return InitOptions(Options{
		Driver:        driver,
		Root:          root,
		Region:        region,
		Endpoint:      endpoint,
		AccessKey:     accessKey,
		SecretKey:     secretKey,
		PublicURLBase: publicURLBase,
		MaxFileSize:   maxFileSize,
	})
}

// InitOptions initializes storage from a structured options value.
func InitOptions(opt Options) error {
	driver := strings.ToLower(strings.TrimSpace(opt.Driver))
	switch driver {
	case "local", "":
		Store = local.New(local.Config{
			Root:       opt.Root,
			NewDirPerm: 0755,
		})
		PrivateBucket = false
	case "kodo", "qiniu":
		if opt.AccessKey == "" || opt.SecretKey == "" {
			return fmt.Errorf("kodo/qiniu storage requires accessKey/secretKey (set QINIU_ACCESS_KEY / QINIU_SECRET_KEY in .env)")
		}
		domain := opt.PublicURLBase
		if domain == "" {
			domain = opt.Endpoint
		}
		s, err := kodo.New(kodo.Config{
			AccessKey: opt.AccessKey,
			SecretKey: opt.SecretKey,
			Bucket:    opt.Root,
			Region:    opt.Region,
			Domain:    domain,
			Private:   opt.Private,
			UseHTTPS:  strings.HasPrefix(domain, "https://"),
		})
		if err != nil {
			return err
		}
		Store = s
		PrivateBucket = opt.Private
		if opt.PublicURLBase == "" {
			opt.PublicURLBase = s.Domain()
		}
	default:
		return fmt.Errorf("unsupported storage driver: %s", opt.Driver)
	}

	MaxFileSize = opt.MaxFileSize
	PublicURLBase = strings.TrimRight(opt.PublicURLBase, "/")
	return nil
}

// Write stores the content from reader to the given key.
func Write(key string, r io.Reader) error {
	if Store == nil {
		return fmt.Errorf("storage not initialized, call Init() first")
	}
	return Store.Write(key, r)
}

// Read returns a reader and size for the object at the given key.
func Read(key string) (io.ReadCloser, int64, error) {
	if Store == nil {
		return nil, 0, fmt.Errorf("storage not initialized, call Init() first")
	}
	return Store.Read(key)
}

// Delete removes the object at the given key (no error if it does not exist).
func Delete(key string) error {
	if Store == nil {
		return fmt.Errorf("storage not initialized, call Init() first")
	}
	return Store.Delete(key)
}

// Exists checks whether the object at the given key exists.
func Exists(key string) (bool, error) {
	if Store == nil {
		return false, fmt.Errorf("storage not initialized, call Init() first")
	}
	return Store.Exists(key)
}

// PublicURL returns the stable (unsigned) access URL for the given key.
func PublicURL(key string) string {
	if Store == nil {
		return ""
	}
	key = strings.TrimPrefix(key, "/")
	if PublicURLBase != "" {
		return PublicURLBase + "/" + key
	}
	return Store.PublicURL(key)
}

// AccessURL returns a client-usable URL for a stored key or already-absolute URL.
// Private buckets get a short-lived signed URL; others are returned as-is / public.
func AccessURL(keyOrURL string) string {
	keyOrURL = strings.TrimSpace(keyOrURL)
	if keyOrURL == "" || Store == nil {
		return keyOrURL
	}
	key, ok := ObjectKey(keyOrURL)
	if !ok {
		return keyOrURL
	}
	if PrivateBucket {
		if u, err := stores.SignedURL(Store, key, time.Hour); err == nil && u != "" {
			return u
		}
	}
	return PublicURL(key)
}

// ObjectKey extracts a storage object key from a key or our CDN URL.
func ObjectKey(keyOrURL string) (string, bool) {
	keyOrURL = strings.TrimSpace(keyOrURL)
	if keyOrURL == "" {
		return "", false
	}
	if !strings.Contains(keyOrURL, "://") {
		return strings.TrimPrefix(keyOrURL, "/"), true
	}
	base := PublicURLBase
	if base == "" {
		if k, ok := Store.(*kodo.Store); ok {
			base = k.Domain()
		}
	}
	if base == "" {
		return "", false
	}
	if !strings.HasPrefix(keyOrURL, base+"/") && keyOrURL != base {
		// also accept http↔https swap
		alt := base
		if strings.HasPrefix(base, "https://") {
			alt = "http://" + strings.TrimPrefix(base, "https://")
		} else if strings.HasPrefix(base, "http://") {
			alt = "https://" + strings.TrimPrefix(base, "http://")
		}
		if !strings.HasPrefix(keyOrURL, alt+"/") {
			return "", false
		}
		base = alt
	}
	u, err := url.Parse(keyOrURL)
	if err != nil {
		return "", false
	}
	key := strings.TrimPrefix(u.Path, "/")
	if key == "" {
		return "", false
	}
	return key, true
}

// OwnsURL reports whether u points at our configured object storage domain.
func OwnsURL(u string) bool {
	if !strings.Contains(u, "://") {
		return false
	}
	_, ok := ObjectKey(u)
	return ok
}

// CheckFileSize validates that the file size is within the allowed limit.
func CheckFileSize(size int64) error {
	if MaxFileSize > 0 && size > MaxFileSize {
		return fmt.Errorf("file size %d exceeds limit %d", size, MaxFileSize)
	}
	return nil
}

// Close releases resources.
func Close() error {
	return nil
}
