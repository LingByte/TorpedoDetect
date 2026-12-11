package parse

import "testing"

func TestExtractVerifyURLFromDataField(t *testing.T) {
	raw := []byte(`{
  "ret":["FAIL_SYS_USER_VALIDATE"],
  "data":{"url":"https://passport.goofish.com/_____tmd_____/punish?x5secdata=abc"}
}`)
	u := ExtractVerifyURL(raw)
	if u == "" || !LooksLikeVerifyURL(u) {
		t.Fatalf("got %q", u)
	}
}

func TestExtractVerifyURLAbsent(t *testing.T) {
	raw := []byte(`{"ret":["RGV587_ERROR::SM"],"data":{}}`)
	if ExtractVerifyURL(raw) != "" {
		t.Fatal("expected empty")
	}
}
