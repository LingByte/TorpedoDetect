// Copyright (c) 2026 lingbyte. All rights reserved.

package crawl

import (
	"context"
	"errors"
	"strconv"

	"github.com/LingByte/TorpedoDetect/internal/service/crawler/workpool"
)

// Deps are adapters used by the default crawl handler.
type Deps struct {
	Sessions SessionPool
	Proxies  ProxyPool
	Fetcher  Fetcher
	Parser   Parser
	Risk     RiskHandler
	Store    Store
	Deduper  Deduper
	Notifier Notifier
}

func (d Deps) withDefaults() Deps {
	if d.Proxies == nil {
		d.Proxies = noopProxyPool{}
	}
	if d.Fetcher == nil {
		d.Fetcher = NoopFetcher{}
	}
	if d.Parser == nil {
		d.Parser = NoopParser{}
	}
	if d.Store == nil {
		d.Store = NoopStore{}
	}
	if d.Deduper == nil {
		d.Deduper = NoopDeduper{}
	}
	if d.Notifier == nil {
		d.Notifier = NoopNotifier{}
	}
	if d.Risk == nil && d.Sessions != nil {
		d.Risk = NewDefaultRisk(d.Sessions)
	}
	return d
}

// NewHandler builds a workpool.TaskHandler: session/proxy → fetch → parse → store → notify.
func NewHandler(deps Deps) workpool.TaskHandler {
	d := deps.withDefaults()
	return func(ctx context.Context, job *workpool.Job, log workpool.TaskLogger) error {
		return Run(ctx, job, log, d)
	}
}

// Run executes one crawl job through the pipeline.
func Run(ctx context.Context, job *workpool.Job, log workpool.TaskLogger, d Deps) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if job != nil && job.Meta["cancel_requested"] == "1" {
		return context.Canceled
	}
	if d.Sessions == nil {
		return errors.New("crawler/crawl: session pool required")
	}

	var sess *Session
	var prox *Proxy
	defer func() {
		if sess != nil {
			d.Sessions.Release(sess)
		}
		if prox != nil {
			d.Proxies.Release(prox)
		}
	}()

	var err error
	sess, err = d.Sessions.Acquire()
	if err != nil {
		log.Error("session_acquire", "err", err.Error())
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	log.Debug("session_acquired", "session", sess.ID)

	prox, err = d.Proxies.Acquire()
	if err != nil {
		log.Error("proxy_acquire", "err", err.Error())
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	log.Debug("proxy_acquired", "proxy", prox.ID)

	req := FetchRequest{Job: job, Session: sess, Proxy: prox}
	raw, ferr := d.Fetcher.Fetch(ctx, req)
	if ferr != nil || (raw != nil && raw.RiskHint != "") {
		_ = d.Risk.Handle(ctx, req, raw, ferr)
	}
	if ferr != nil {
		log.Error("fetch", "err", ferr.Error())
		return ferr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	status := 0
	if raw != nil {
		status = raw.StatusCode
	}
	log.Info("fetched", "status", strconv.Itoa(status), "task", string(TaskOf(job)))

	items, perr := d.Parser.Parse(ctx, job, raw)
	if perr != nil {
		log.Error("parse", "err", perr.Error())
		return perr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	items, derr := d.Deduper.FilterNew(ctx, items)
	if derr != nil {
		log.Error("dedup", "err", derr.Error())
		return derr
	}
	if err := d.Store.SaveItems(ctx, job, items); err != nil {
		log.Error("save_items", "err", err.Error())
		return err
	}
	_ = d.Notifier.Notify(ctx, job, items)
	_ = d.Store.SaveJob(ctx, job)
	log.Info("saved", "items", strconv.Itoa(len(items)))
	return nil
}

type noopProxyPool struct{}

func (noopProxyPool) Acquire() (*Proxy, error) { return &Proxy{ID: "noop"}, nil }
func (noopProxyPool) Release(*Proxy)           {}
func (noopProxyPool) CountEnabled() int        { return 0 }
