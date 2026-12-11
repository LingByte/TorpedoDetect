// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

// 三个独立协程池名称（workpool.Config.Name / Job.Pool）。
const (
	PoolListing  = "listing"  // 商品列表：关键词搜索 / 卖家在售
	PoolDetail   = "detail"   // 商品详情：EnrichDetails
	PoolMerchant = "merchant" // 商家画像：FetchSeller + 自动订阅判定
)

// Job kinds（各池内 Handler 注册名）。
const (
	KindListingSearch = "listing.search" // 冷启动 / Rival / Watch：Search
	KindListingSeller = "listing.seller" // Scout：ListSellerItems
	KindListingEnrich = "listing.enrich" // 详情富化
	KindMerchantFetch = "merchant.fetch" // 拉商家画像并决定是否订阅
)
