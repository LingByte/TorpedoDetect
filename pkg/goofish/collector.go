package goofish

import "context"

// EnrichProgress is called after each detail attempt.
// ok is true when detail fetch succeeded for that item.
type EnrichProgress func(item Item, index, total int, ok bool)

// Collector is the crawl plane for public on-sale listings.
// Typical flow: Search (fast list cards) → EnrichDetails (slow per-item detail).
type Collector interface {
	// Name identifies the upstream adapter (e.g. "goofish").
	Name() string

	// Search returns list cards only (title/price/seller sketch; no detail round-trip).
	Search(ctx context.Context, q Query) ([]Item, error)

	// EnrichDetails fills want/browse/description/images via detail API (throttled).
	EnrichDetails(ctx context.Context, items []Item, onProgress EnrichProgress) error

	// FetchSeller loads a personal-page profile by seller userId.
	FetchSeller(ctx context.Context, sellerID string) (Seller, error)

	// ListSellerItems lists items on a seller's personal page (paginated).
	ListSellerItems(ctx context.Context, q SellerItemsQuery) ([]Item, error)
}
