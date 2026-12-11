// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupSessionTest(t *testing.T) (*Handlers, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:session_api?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.Session{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cfg := &configs.Config{}
	cfg.Radar.ProfileDir = "data/goofish-profile"
	cfg.Radar.Headless = true
	h := New(cfg, AppInfo{Name: "test", Version: "0"}, db)

	r := gin.New()
	api := apidocs.Mount(r, apidocs.Options{
		Title:       "test",
		Version:     "0",
		EnabledFunc: func() bool { return false },
	})
	h.Register(r, api)
	return h, r
}

func TestSessionCRUD(t *testing.T) {
	_, r := setupSessionTest(t)

	// Create with empty body → auto profile + pending name
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Code int            `json:"code"`
		Data models.Session `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Data.ID == 0 {
		t.Fatalf("unexpected create data: %+v", created.Data)
	}
	if created.Data.Name != sessionPendingName {
		t.Fatalf("expected pending name, got %q", created.Data.Name)
	}
	if created.Data.ProfileDir == "" {
		t.Fatal("expected auto profileDir")
	}
	id := strconv.FormatUint(uint64(created.Data.ID), 10)

	// List
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/sessions", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list status=%d", w.Code)
	}

	// Get
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+id, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", w.Code, w.Body.String())
	}

	// Update alias / enabled
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/sessions/"+id, bytes.NewBufferString(`{"enabled":false,"name":"主号"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("patch status=%d body=%s", w.Code, w.Body.String())
	}
	var updated struct {
		Data models.Session `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &updated)
	if updated.Data.Enabled || updated.Data.Name != "主号" {
		t.Fatalf("unexpected update: %+v", updated.Data)
	}

	// Delete
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/sessions/"+id, nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", w.Code, w.Body.String())
	}

	// Get after delete
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+id, nil))
	if w.Code == http.StatusOK {
		var env struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &env)
		if env.Code == 200 {
			t.Fatalf("expected not found after delete, body=%s", w.Body.String())
		}
	}
}

func TestCreateSessionEmptyBody(t *testing.T) {
	_, r := setupSessionTest(t)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sessions", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body.String())
	}
	var created struct {
		Data models.Session `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.Data.ProfileDir == "" {
		t.Fatal("expected default profileDir")
	}
	if created.Data.Status != models.SessionStatusNeedLogin {
		t.Fatalf("status=%s", created.Data.Status)
	}
}
