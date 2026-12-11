// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package media

import (
	"fmt"
	"strings"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/pkg/stores"
	"github.com/LingByte/TorpedoDetect/pkg/stores/kodo"
	"github.com/LingByte/TorpedoDetect/pkg/stores/local"
)

// KeyPrefix marks objects we mirrored into object storage.
const KeyPrefix = "td/"

// OpenStore builds a stores.Store from StorageConfig (nil if disabled / incomplete).
func OpenStore(cfg configs.StorageConfig) (stores.Store, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driver == "" || driver == "none" || driver == "off" {
		return nil, nil
	}
	switch driver {
	case "kodo", "qiniu":
		if cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Root == "" {
			return nil, fmt.Errorf("qiniu/kodo needs accessKey, secretKey, bucket(root)")
		}
		return kodo.New(kodo.Config{
			AccessKey:  cfg.AccessKey,
			SecretKey:  cfg.SecretKey,
			BucketName: cfg.Root,
			Domain:     cfg.PublicURLBase,
			Private:    cfg.Private,
			Region:     cfg.Region,
		}), nil
	case "local":
		root := cfg.Root
		if root == "" {
			root = "data/uploads"
		}
		return local.New(local.Config{Root: root}), nil
	default:
		return nil, fmt.Errorf("unsupported storage driver %q", driver)
	}
}

// IsMirroredKey reports whether ref is an object-storage key we own.
func IsMirroredKey(ref string) bool {
	return strings.HasPrefix(ref, KeyPrefix)
}

// ResolveURL turns a stored ref into a browser URL (signed when private).
func ResolveURL(store stores.Store, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if store != nil && IsMirroredKey(ref) {
		if u := store.PublicURL(ref); u != "" {
			return u
		}
	}
	return ref
}
