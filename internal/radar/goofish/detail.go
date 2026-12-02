// Copyright (c) 2026 lingbyte. All rights reserved.

package goofish

import (
	"encoding/json"
	"fmt"
	"strings"
)

// parseDetailEngagement extracts want/browse/collect from idle.pc.detail payload.
func parseDetailEngagement(raw []byte) (want, browse, favor int, err error) {
	var env mtopEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return 0, 0, 0, fmt.Errorf("invalid detail json: %w", err)
	}
	ret := strings.Join(env.Ret, ",")
	if err := classifyRet(ret); err != nil {
		return 0, 0, 0, err
	}
	var root map[string]any
	if len(env.Data) == 0 {
		return 0, 0, 0, nil
	}
	if err := json.Unmarshal(env.Data, &root); err != nil {
		return 0, 0, 0, err
	}
	itemDO, _ := root["itemDO"].(map[string]any)
	if itemDO == nil {
		// some payloads nest under data.item
		if item, ok := root["item"].(map[string]any); ok {
			itemDO, _ = item["itemDO"].(map[string]any)
		}
	}
	if itemDO == nil {
		return 0, 0, 0, nil
	}
	want = firstInt(itemDO["wantCnt"], itemDO["wantNum"], itemDO["want"])
	browse = firstInt(itemDO["browseCnt"], itemDO["browseNum"], itemDO["viewCnt"])
	favor = firstInt(itemDO["collectCnt"], itemDO["collectNum"], itemDO["favorCnt"])
	return want, browse, favor, nil
}
