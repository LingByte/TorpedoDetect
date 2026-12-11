// Copyright (c) 2026 LingByte. All rights reserved.
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"

	"github.com/LingByte/TorpedoDetect/internal/models"
	"github.com/LingByte/TorpedoDetect/pkg/goofish"
)

func itemToListing(it goofish.Item, keyword string) *models.Listing {
	return itemToListingTrack(it, keyword, 0)
}

func itemToListingTrack(it goofish.Item, keyword string, trackID uint) *models.Listing {
	var imgs string
	if len(it.ImageURLs) > 0 {
		b, _ := json.Marshal(it.ImageURLs)
		imgs = string(b)
	}
	l := &models.Listing{
		ItemID:          it.ItemID,
		Title:           it.Title,
		Description:     it.Description,
		Price:           it.Price,
		WantCount:       it.WantCount,
		BrowseCount:     it.BrowseCount,
		CollectCount:    it.CollectCount,
		Location:        it.Location,
		SellerNick:      it.SellerNick,
		SellerID:        it.SellerID,
		ImageURL:        it.ImageURL,
		ImageURLs:       imgs,
		ItemURL:         it.ItemURL,
		ConditionLabel:  it.Condition,
		Keyword:         keyword,
		DetailFetchedAt: it.DetailFetchedAt,
	}
	if trackID > 0 {
		tid := trackID
		l.TrackID = &tid
	}
	return l
}

func trackIDPtr(id uint) *uint {
	if id == 0 {
		return nil
	}
	return &id
}

func sellerToMerchant(s goofish.Seller) *models.Merchant {
	return &models.Merchant{
		SellerID:   s.SellerID,
		Nick:       s.Nick,
		Avatar:     s.Avatar,
		Location:   s.Location,
		Intro:      s.Intro,
		ItemCount:  s.ItemCount,
		SoldCount:  s.SoldCount,
		Fans:       s.Fans,
		Following:  s.Following,
		CreditText: s.CreditText,
		HasShop:    s.HasShop,
		ProfileURL: s.ProfileURL,
	}
}
