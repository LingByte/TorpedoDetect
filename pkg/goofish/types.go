package goofish

import "time"

// Query is one keyword search request.
type Query struct {
	Keyword  string
	Pages    int // <=0 means implementation default (usually 1)
	MinPrice *float64
	MaxPrice *float64

	// IncludeShops omits quickFilter:filterPersonal when true (default: personal only).
	IncludeShops bool
	// Region keeps items whose Location contains this substring (client-side).
	Region string
	// Condition keeps items whose Condition contains this substring (best after EnrichDetails).
	Condition string
}

// Item is a normalized on-sale listing snapshot.
type Item struct {
	ItemID       string
	Title        string
	Price        float64
	WantCount    int
	BrowseCount  int
	CollectCount int
	Location     string
	SellerNick   string
	SellerID     string
	ImageURL     string
	ImageURLs    []string
	ItemURL      string
	Description  string
	Condition    string // 成色，多来自详情
	// DetailFetchedAt is set after a successful detail enrich.
	DetailFetchedAt *time.Time
}

// Account is the signed-in identity (from cookies such as unb).
type Account struct {
	UserID string
	Nick   string
}

// Seller is a Goofish personal-page profile snapshot.
type Seller struct {
	SellerID   string
	Nick       string
	Avatar     string
	Location   string
	Intro      string
	ItemCount  int
	SoldCount  int
	Fans       int
	Following  int
	CreditText string
	HasShop    bool
	ProfileURL string
}

// SellerItemsQuery lists a seller's personal-page items.
type SellerItemsQuery struct {
	SellerID   string
	Pages      int  // 1–5; <=0 → 1
	OnSaleOnly bool // true → prefer「在售」分组；CLI 默认 true
}
