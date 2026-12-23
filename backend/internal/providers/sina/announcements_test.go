package sina

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/foundation"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func encodeGB18030(t *testing.T, text string) []byte {
	t.Helper()
	out, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSinaAnnouncementFallbackParsesGBKListAndNestedDetailHTML(t *testing.T) {
	listHTML := `<html><body><div class="datelist"><ul>
2026-11-27&nbsp;<a target='_blank' href='/corp/view/vCB_AllBulletinDetail.php?stockid=601816&id=12725854'>京沪高铁：2026年中期权益分派实施公告</a><br>
2026-12-15&nbsp;<a target='_blank' href='/corp/view/vCB_AllBulletinDetail.php?stockid=601816&id=12758935'>京沪高铁：关于向控股子公司提供委托贷款进展的公告</a><br>
</ul></div></body></html>`

	detailDividend := `<html><body><div id="content">
<div><p>证券代码：601816 京沪高速铁路股份有限公司2026年中期权益分派实施公告</p></div>
<script>var ignored = "should not appear";</script>
<div><p>本次利润分配每股派发现金红利0.0789元（含税），共计派发现金红利3,860,236,102.29元。</p><p>除权（息）日：2026/12/3。</p></div>
</div></body></html>`

	detailLoan := `<html><body><div id="content">
<p>京沪高铁向控股子公司京福安徽公司提供委托贷款3亿元，固定利率2.11%/年。</p>
</div></body></html>`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=gb2312")
		switch {
		case strings.Contains(r.URL.Path, "vCB_AllBulletin/stockid/601816.phtml"):
			_, _ = w.Write(encodeGB18030(t, listHTML))
		case r.URL.Query().Get("id") == "12725854":
			_, _ = w.Write(encodeGB18030(t, detailDividend))
		case r.URL.Query().Get("id") == "12758935":
			_, _ = w.Write(encodeGB18030(t, detailLoan))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(WithBulletinBaseURL(server.URL), WithHTTPClient(server.Client()))
	items := []foundation.MarketResearchItem{
		{
			Kind:        "announcement",
			ID:          "AN202611261832070425",
			Symbol:      "601816.SH",
			Title:       "京沪高铁:京沪高速铁路股份有限公司2026年中期权益分派实施公告",
			PublishedAt: time.Date(2026, 11, 27, 0, 0, 0, 0, foundation.AStockLocation),
		},
		{
			Kind:        "announcement",
			ID:          "AN202612141832695808",
			Symbol:      "601816.SH",
			Title:       "京沪高铁:京沪高速铁路股份有限公司关于向控股子公司提供委托贷款进展的公告",
			PublishedAt: time.Date(2026, 12, 15, 0, 0, 0, 0, foundation.AStockLocation),
		},
	}

	filled := client.FillStockAnnouncementBodies(context.Background(), "601816.SH", items, []int{0, 1})
	if filled != 2 {
		t.Fatalf("expected 2 filled bodies, got %d", filled)
	}
	if !strings.Contains(items[0].Content, "0.0789元") || !strings.Contains(items[0].Content, "2026/12/3") || strings.Contains(items[0].Content, "ignored") {
		t.Fatalf("unexpected dividend body: %q", items[0].Content)
	}
	if !strings.Contains(items[1].Content, "2.11%/年") {
		t.Fatalf("unexpected loan body: %q", items[1].Content)
	}

	direct, err := client.MarketAnnouncementContent(context.Background(), "sina:601816:12725854")
	if err != nil || !strings.Contains(direct, "0.0789元") {
		t.Fatalf("direct lookup failed: body=%q err=%v", direct, err)
	}
	list, err := client.StockAnnouncementList(context.Background(), "601816.SH")
	if err != nil || len(list) != 2 || list[0].ID != "sina:601816:12725854" {
		t.Fatalf("list failed: items=%+v err=%v", list, err)
	}
}
