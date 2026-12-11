// Package goofish holds shared contracts for the Goofish (闲鱼) crawl kernel:
// Item/Query/Account, Collector, and sentinel errors.
//
// Implementations live in subpackages:
//   - goofish/chrome  — resolve / download browser
//   - goofish/session — Chrome profile session
//   - goofish/parse   — mtop JSON → Item
//   - goofish/browser — Collector.Search implementation
package goofish
