package browser

import "time"

func (c *Collector) captureDetailFromItemPage(_, itemURL string) ([]byte, bool) {
	return c.session.CaptureNetworkJSON(itemURL, "mtop.taobao.idle.pc.detail", 35*time.Second, 12*time.Second)
}
