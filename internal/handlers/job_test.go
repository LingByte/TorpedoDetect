// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LingByte/TorpedoDetect/internal/configs"
	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/apidocs"
	"github.com/LingByte/TorpedoDetect/pkg/workpool"
	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupJobTest(t *testing.T) (*Handlers, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:job_api?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = db.AutoMigrate(&models.Session{})
	h := New(&configs.Config{}, AppInfo{Name: "t", Version: "0"}, db)
	if h.jobs == nil {
		t.Fatal("expected job store")
	}
	t.Cleanup(func() {
		_ = h.StopPools(t.Context())
	})
	r := gin.New()
	api := apidocs.Mount(r, apidocs.Options{
		Title: "t", Version: "0", EnabledFunc: func() bool { return false },
	})
	h.Register(r, api)
	return h, r
}

func TestJobCRUD(t *testing.T) {
	_, r := setupJobTest(t)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/jobs", bytes.NewBufferString(`{"kind":"enrich","pool":"radar","payload":{"x":1}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	var created struct {
		Data workpool.Job `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if created.Data.ID == "" || created.Data.Kind != "enrich" {
		t.Fatalf("%+v", created.Data)
	}
	id := created.Data.ID

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/jobs?pool=radar", nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/jobs/"+id, bytes.NewBufferString(`{"status":"succeeded"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/jobs/by-status?status=succeeded&pool=radar", nil))
	if w.Code != http.StatusOK {
		t.Fatal(w.Body.String())
	}
	var purged struct {
		Data struct {
			Deleted int64 `json:"deleted"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &purged)
	if purged.Data.Deleted != 1 {
		t.Fatalf("deleted=%d", purged.Data.Deleted)
	}
}
