// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

// Package kodo implements stores.Store for Qiniu Kodo object storage.
package kodo

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/stores"
	"github.com/qiniu/go-sdk/v7/auth"
	"github.com/qiniu/go-sdk/v7/storage"
)

// Config holds Qiniu Kodo credentials and bucket settings.
type Config struct {
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string // huanan | huabei | huadong | beimei | xinjiapo | z0/z1/z2...
	Domain    string // CDN / custom domain, e.g. https://soul.lingecho.com
	Private   bool
	UseHTTPS  bool
}

// Store implements stores.Store and stores.PrivateURLSigner.
type Store struct {
	mac      *auth.Credentials
	bucket   string
	domain   string
	private  bool
	cfg      storage.Config
	bm       *storage.BucketManager
	uploader *storage.FormUploader
}

// New creates a Qiniu Kodo store.
func New(cfg Config) (*Store, error) {
	if cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, fmt.Errorf("kodo: accessKey and secretKey are required")
	}
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("kodo: bucket is required")
	}
	domain := strings.TrimRight(strings.TrimSpace(cfg.Domain), "/")
	if domain == "" {
		return nil, fmt.Errorf("kodo: domain (publicUrlBase) is required")
	}
	if !strings.HasPrefix(domain, "http://") && !strings.HasPrefix(domain, "https://") {
		domain = "https://" + domain
	}

	mac := auth.New(cfg.AccessKey, cfg.SecretKey)
	scfg := storage.Config{
		UseHTTPS:      cfg.UseHTTPS || strings.HasPrefix(domain, "https://"),
		UseCdnDomains: true,
	}
	if z := zoneOf(cfg.Region); z != nil {
		scfg.Zone = z
	}

	return &Store{
		mac:      mac,
		bucket:   cfg.Bucket,
		domain:   domain,
		private:  cfg.Private,
		cfg:      scfg,
		bm:       storage.NewBucketManager(mac, &scfg),
		uploader: storage.NewFormUploader(&scfg),
	}, nil
}

func zoneOf(region string) *storage.Zone {
	switch strings.ToLower(strings.TrimSpace(region)) {
	case "", "huanan", "z2", "south", "cn-south-1":
		return &storage.ZoneHuanan
	case "huabei", "z1", "north", "cn-north-1":
		return &storage.ZoneHuabei
	case "huadong", "z0", "east", "cn-east-1":
		return &storage.ZoneHuadong
	case "huadong2", "cn-east-2":
		return &storage.ZoneHuadongZheJiang2
	case "beimei", "na0", "north-america":
		return &storage.ZoneBeimei
	case "xinjiapo", "as0", "singapore":
		return &storage.ZoneXinjiapo
	default:
		return &storage.ZoneHuanan
	}
}

// Private reports whether the bucket requires signed download URLs.
func (s *Store) Private() bool { return s.private }

// Domain returns the configured CDN domain (no trailing slash).
func (s *Store) Domain() string { return s.domain }

// Write uploads reader contents to key (overwrite).
func (s *Store) Write(key string, r io.Reader) error {
	key = strings.TrimPrefix(key, "/")
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	putPolicy := storage.PutPolicy{
		Scope: s.bucket + ":" + key, // overwrite existing
	}
	upToken := putPolicy.UploadToken(s.mac)
	ret := storage.PutRet{}
	return s.uploader.Put(context.Background(), &ret, upToken, key, bytes.NewReader(body), int64(len(body)), nil)
}

// Read downloads the object at key.
func (s *Store) Read(key string) (io.ReadCloser, int64, error) {
	key = strings.TrimPrefix(key, "/")
	u, err := s.SignedURL(key, stores.DefaultSignedURLTTL)
	if err != nil {
		return nil, 0, err
	}
	resp, err := http.Get(u)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, 0, stores.ErrAttachmentNotExist
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, 0, &stores.StoreError{Code: resp.StatusCode, Message: "kodo read failed: " + resp.Status}
	}
	return resp.Body, resp.ContentLength, nil
}

// Delete removes the object at key.
func (s *Store) Delete(key string) error {
	key = strings.TrimPrefix(key, "/")
	err := s.bm.Delete(s.bucket, key)
	if err == nil {
		return nil
	}
	if isNotFound(err) {
		return nil
	}
	return err
}

// Exists reports whether key exists in the bucket.
func (s *Store) Exists(key string) (bool, error) {
	key = strings.TrimPrefix(key, "/")
	_, err := s.bm.Stat(s.bucket, key)
	if err == nil {
		return true, nil
	}
	if isNotFound(err) {
		return false, nil
	}
	return false, err
}

// PublicURL returns the stable (unsigned) CDN URL for key — safe to persist in DB.
func (s *Store) PublicURL(key string) string {
	key = strings.TrimPrefix(key, "/")
	return storage.MakePublicURLv2(s.domain, key)
}

// SignedURL implements stores.PrivateURLSigner.
func (s *Store) SignedURL(key string, expires time.Duration) (string, error) {
	key = strings.TrimPrefix(key, "/")
	if expires <= 0 {
		expires = stores.DefaultSignedURLTTL
	}
	if expires > stores.MaxPresignTTL {
		expires = stores.MaxPresignTTL
	}
	if !s.private {
		return s.PublicURL(key), nil
	}
	deadline := time.Now().Add(expires).Unix()
	return storage.MakePrivateURLv2(s.mac, s.domain, key, deadline), nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if e, ok := err.(*storage.ErrorInfo); ok {
		return e.Code == 612 || e.Code == 404
	}
	msg := err.Error()
	return strings.Contains(msg, "no such file") ||
		strings.Contains(msg, "612") ||
		strings.Contains(msg, "404")
}
