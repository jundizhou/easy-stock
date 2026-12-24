package tencent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValuationBatchPreservesTrailingBasisAndMissingFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "sh600519,sz000001,sh600000" {
			t.Errorf("not one deduplicated batch: %s", r.URL)
		}
		for _, symbol := range []string{"sh600519", "sz000001", "sh600000"} {
			f := make([]string, 54)
			f[2] = symbol[2:]
			f[30] = "20260930161458"
			f[39] = "19.32"
			f[46] = "6.26"
			f[52] = "17.67"
			f[53] = "19.11"
			if symbol == "sz000001" {
				f[39] = "--"
				f[46] = "NaN"
			}
			if symbol == "sh600000" {
				f[2] = "600999"
			}
			fmt.Fprintf(w, "v_%s=\"%s\";\n", symbol, strings.Join(f, "~"))
		}
	}))
	defer server.Close()
	c := NewClient(WithQuoteBaseURL(server.URL), WithHTTPClient(server.Client()))
	values, err := c.StockValuations(context.Background(), []string{"600519.SH", "000001.SZ", "600000.SH", "600519.SH"})
	if err != nil || len(values) != 2 {
		t.Fatal(values, err)
	}
	v := values[0]
	if v.PETTM == nil || *v.PETTM != 19.32 || v.PB == nil || *v.PB != 6.26 {
		t.Fatal("TTM confused with dynamic/static PE", v)
	}
	_, offset := v.TradeTime.Zone()
	if offset != 8*3600 || v.Meta.Source != "tencent:stock-valuation" || v.Meta.FetchedAt.IsZero() {
		t.Fatal(v)
	}
	if values[1].PETTM != nil || values[1].PB != nil {
		t.Fatal("missing became zero/cheap", values[1])
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = c.StockValuations(ctx, []string{"600519.SH"}); err == nil {
		t.Fatal("cancellation lost")
	}
	if !v.Current("600519.SH", time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("holiday valuation incorrectly expired")
	}
}

func TestValuationParsesMarketCapDividendYieldAndNegativePE(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f1 := make([]string, 66)
		f1[2], f1[30], f1[39], f1[44], f1[45], f1[46], f1[64] = "688521", "20261224150000", "-42.50", "446.40", "446.40", "16.18", "0.00"
		f2 := make([]string, 66)
		f2[2], f2[30], f2[39], f2[44], f2[45], f2[46], f2[64] = "601398", "20261224150000", "8.19", "23806.76", "31470.67", "0.79", "3.62"
		fmt.Fprintf(w, "v_sh688521=\"%s\";\nv_sh601398=\"%s\";\n", strings.Join(f1, "~"), strings.Join(f2, "~"))
	}))
	defer server.Close()
	c := NewClient(WithQuoteBaseURL(server.URL), WithHTTPClient(server.Client()))
	values, err := c.StockValuations(context.Background(), []string{"688521.SH", "601398.SH"})
	if err != nil || len(values) != 2 {
		t.Fatalf("unexpected values=%+v err=%v", values, err)
	}
	loss := values[0]
	if loss.PETTM != nil || !loss.PETTMNegative || loss.TotalMarketCap == nil || *loss.TotalMarketCap != 446.40*1e8 || loss.DividendYield != nil {
		t.Fatalf("unexpected negative-PE stock valuation: %+v", loss)
	}
	bank := values[1]
	if bank.PETTM == nil || *bank.PETTM != 8.19 || bank.PETTMNegative || bank.TotalMarketCap == nil || *bank.TotalMarketCap != 31470.67*1e8 || bank.DividendYield == nil || *bank.DividendYield != 3.62 {
		t.Fatalf("unexpected bank valuation: %+v", bank)
	}
}
