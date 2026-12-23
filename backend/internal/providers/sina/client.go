package sina

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"easy-stock/backend/internal/foundation"
	"golang.org/x/text/encoding/simplifiedchinese"
)

type Client struct {
	baseURL                string
	kLineBaseURL           string
	moneyFlowBaseURL       string
	sectorMoneyFlowBaseURL string
	financialBaseURL       string
	bulletinBaseURL        string
	// listBaseURL 是全市场列表（Market_Center.getHQNodeData）的入口，
	// 监控引擎在拿不到东财 clist 时用它兜底取全市场快照。
	listBaseURL string
	httpClient  *http.Client
}

type Option func(*Client)

func WithBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(baseURL, "/")
	}
}

func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

func WithKLineBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.kLineBaseURL = strings.TrimRight(baseURL, "/")
	}
}

func WithMoneyFlowBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.moneyFlowBaseURL = strings.TrimRight(baseURL, "/")
	}
}

func WithSectorMoneyFlowBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.sectorMoneyFlowBaseURL = strings.TrimRight(baseURL, "/")
	}
}

// WithListBaseURL 换掉全市场列表的入口，测试用本地假上游时指定。
func WithListBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.listBaseURL = strings.TrimRight(baseURL, "/")
	}
}

// WithBulletinBaseURL 替换新浪公司公告页入口，测试用本地假上游时指定。
func WithBulletinBaseURL(baseURL string) Option {
	return func(c *Client) {
		c.bulletinBaseURL = strings.TrimRight(baseURL, "/")
	}
}

func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL:                "https://hq.sinajs.cn",
		kLineBaseURL:           "https://quotes.sina.cn/cn/api/jsonp_v2.php/callback/CN_MarketDataService.getKLineData",
		moneyFlowBaseURL:       "https://vip.stock.finance.sina.com.cn/quotes_service/api/json_v2.php/MoneyFlow.ssl_bkzj_ssggzj",
		sectorMoneyFlowBaseURL: "https://vip.stock.finance.sina.com.cn/quotes_service/api/json_v2.php/MoneyFlow.ssl_bkzj_bk",
		financialBaseURL:       "https://quotes.sina.cn/cn/api/openapi.php/CompanyFinanceService.getFinanceReport2022",
		bulletinBaseURL:        "https://vip.stock.finance.sina.com.cn",
		listBaseURL:            "https://vip.stock.finance.sina.com.cn/quotes_service/api/json_v2.php/Market_Center.getHQNodeData",
		httpClient:             &http.Client{Timeout: 10 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// RawKLine uses Sina's unadjusted market-price endpoint. Volume is in units,
// and absent turnover amount stays missing rather than being estimated.
func (c *Client) RawKLine(ctx context.Context, symbol, period string, limit int) ([]foundation.KLine, error) {
	if period != "day" {
		return nil, fmt.Errorf("raw ETF history supports daily bars")
	}
	return c.KLine(ctx, symbol, period, limit)
}

func (c *Client) KLine(ctx context.Context, symbol string, period string, limit int) ([]foundation.KLine, error) {
	normalized, err := foundation.NormalizeSymbol(symbol)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 120
	}
	scale := sinaKLineScale(period)
	if scale == "" {
		return nil, fmt.Errorf("unsupported period %q", period)
	}
	values := url.Values{}
	values.Set("symbol", normalized.Sina)
	values.Set("scale", scale)
	values.Set("ma", "no")
	values.Set("datalen", strconv.Itoa(limit))
	requestURL := c.kLineBaseURL + "?" + values.Encode()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", "https://finance.sina.com.cn")
	req.Header.Set("User-Agent", "Mozilla/5.0 easy-stock/0.1")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sina kline http status %d", resp.StatusCode)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	meta := foundation.SourceMeta{
		Source:    "sina",
		SourceURL: requestURL,
		FetchedAt: time.Now(),
		LatencyMS: time.Since(start).Milliseconds(),
	}
	return parseKLineJSONP(decodeSinaBody(bodyBytes, resp.Header.Get("Content-Type")), normalized.Canonical, meta)
}

func (c *Client) Realtime(ctx context.Context, symbols []string) ([]foundation.Quote, error) {
	if len(symbols) == 0 {
		return nil, fmt.Errorf("symbols is required")
	}
	normalized := make([]foundation.Symbol, 0, len(symbols))
	sinaCodes := make([]string, 0, len(symbols))
	for _, symbol := range symbols {
		n, err := foundation.NormalizeSymbol(symbol)
		if err != nil {
			return nil, err
		}
		normalized = append(normalized, n)
		sinaCodes = append(sinaCodes, realtimeCode(n))
	}

	values := url.Values{}
	values.Set("rn", strconv.FormatInt(time.Now().UnixMilli(), 10))
	values.Set("list", strings.Join(sinaCodes, ","))
	requestURL := c.requestURL(values)

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Host", "hq.sinajs.cn")
	req.Header.Set("Referer", "https://finance.sina.com.cn/")
	req.Header.Set("User-Agent", "Mozilla/5.0 easy-stock/0.1")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sina http status %d", resp.StatusCode)
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	body := decodeSinaBody(bodyBytes, resp.Header.Get("Content-Type"))
	meta := foundation.SourceMeta{
		Source:    "sina",
		SourceURL: requestURL,
		FetchedAt: time.Now(),
		LatencyMS: time.Since(start).Milliseconds(),
	}
	return parseRealtime(body, normalized, meta)
}

func (c *Client) requestURL(values url.Values) string {
	if strings.Contains(c.baseURL, "hq.sinajs.cn") {
		return c.baseURL + "/rn=" + values.Get("rn") + "&list=" + values.Get("list")
	}
	return c.baseURL + "?" + values.Encode()
}

func sinaKLineScale(period string) string {
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "", "day", "daily", "101", "240":
		return "240"
	case "week", "weekly", "102", "1200":
		return "1200"
	case "month", "monthly", "103", "7200":
		return "7200"
	case "1", "5", "15", "30", "60":
		return period
	default:
		return ""
	}
}

type sinaKLineItem struct {
	Day    string `json:"day"`
	Open   string `json:"open"`
	High   string `json:"high"`
	Low    string `json:"low"`
	Close  string `json:"close"`
	Volume string `json:"volume"`
}

func parseKLineJSONP(body string, symbol string, meta foundation.SourceMeta) ([]foundation.KLine, error) {
	start := strings.Index(body, "[")
	end := strings.LastIndex(body, "]")
	if start < 0 || end < start {
		return nil, fmt.Errorf("sina kline response has no JSON array")
	}
	var rawItems []sinaKLineItem
	if err := json.Unmarshal([]byte(body[start:end+1]), &rawItems); err != nil {
		return nil, err
	}
	items := make([]foundation.KLine, 0, len(rawItems))
	for _, raw := range rawItems {
		day, err := parseKLineTime(raw.Day)
		if err != nil {
			return nil, err
		}
		open, _ := strconv.ParseFloat(raw.Open, 64)
		high, _ := strconv.ParseFloat(raw.High, 64)
		low, _ := strconv.ParseFloat(raw.Low, 64)
		closePrice, _ := strconv.ParseFloat(raw.Close, 64)
		volume, _ := strconv.ParseFloat(raw.Volume, 64)
		items = append(items, foundation.KLine{
			Symbol: symbol,
			Time:   day,
			Open:   open,
			High:   high,
			Low:    low,
			Close:  closePrice,
			Volume: volume,
			Meta:   meta,
		})
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("sina returned no kline bars")
	}
	return items, nil
}

func parseKLineTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid kline time %q", value)
}

func decodeSinaBody(body []byte, contentTypes ...string) string {
	contentType := strings.ToLower(strings.Join(contentTypes, " "))
	if strings.Contains(contentType, "gb18030") || strings.Contains(contentType, "gbk") || strings.Contains(contentType, "gb2312") {
		decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body)
		if err == nil {
			return string(decoded)
		}
	}
	if utf8.Valid(body) {
		return string(body)
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(body)
	if err != nil {
		return string(body)
	}
	return string(decoded)
}

func realtimeCode(symbol foundation.Symbol) string {
	if symbol.Market == "HK" {
		return "rt_" + symbol.Sina
	}
	return symbol.Sina
}

func parseRealtime(body string, symbols []foundation.Symbol, meta foundation.SourceMeta) ([]foundation.Quote, error) {
	lines := strings.Split(body, ";")
	byCode := map[string]foundation.Symbol{}
	for _, symbol := range symbols {
		byCode[realtimeCode(symbol)] = symbol
	}
	quotes := make([]foundation.Quote, 0, len(symbols))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		left, payload, ok := strings.Cut(line, "\"")
		if !ok {
			continue
		}
		payload, _, _ = strings.Cut(payload, "\"")
		code := strings.TrimPrefix(strings.TrimSpace(left), "var hq_str_")
		code = strings.TrimSuffix(code, "=")
		symbol, ok := byCode[code]
		if !ok {
			continue
		}
		fields := strings.Split(payload, ",")
		// 港股与 A 股的行情串不是同一套字段：港股前 19 列包含量价与时间、买卖盘五档缺失、
		// 日期时间用斜杠格式。按市场分流，避免港股落进 A 股解析拿不到行情。
		if symbol.Market == "HK" {
			if quote, ok := parseHongKongRealtime(fields, symbol, meta); ok {
				quotes = append(quotes, quote)
			}
			continue
		}
		if len(fields) < 32 || fields[0] == "" {
			continue
		}
		open, _ := strconv.ParseFloat(fields[1], 64)
		prevClose, _ := strconv.ParseFloat(fields[2], 64)
		price, _ := strconv.ParseFloat(fields[3], 64)
		high, _ := strconv.ParseFloat(fields[4], 64)
		low, _ := strconv.ParseFloat(fields[5], 64)
		volume, _ := strconv.ParseFloat(fields[8], 64)
		amount, _ := strconv.ParseFloat(fields[9], 64)
		change := price - prevClose
		changePercent := 0.0
		if prevClose != 0 {
			changePercent = change / prevClose * 100
		}
		tradeTime, _ := time.ParseInLocation("2006-01-02 15:04:05", fields[30]+" "+fields[31], time.FixedZone("Asia/Shanghai", 8*3600))
		quotes = append(quotes, foundation.Quote{
			Book:          parseRealtimeBook(fields),
			Symbol:        symbol.Canonical,
			Volume:        volume,
			Amount:        amount,
			Name:          fields[0],
			Price:         price,
			Open:          open,
			PreviousClose: prevClose,
			High:          high,
			Low:           low,
			Change:        change,
			ChangePercent: changePercent,
			TradeTime:     tradeTime,
			Meta:          meta,
		})
	}
	if len(quotes) == 0 {
		return nil, fmt.Errorf("sina returned no quotes")
	}
	return quotes, nil
}

// sinaHongKongLocation 港股交易时钟：香港与上海同为 UTC+8，但用独立时区名
// 表达，避免读代码时把港股时间当成 A 股时段。
var sinaHongKongLocation = time.FixedZone("Asia/Hong_Kong", 8*3600)

// parseHongKongRealtime 解析新浪港股行情串。
//
// 字段布局（19 列）：0 英文名、1 中文名、2 今开、3 昨收、4 最高、5 最低、
// 6 现价、7 涨跌额、8 涨跌幅、9 买一价、10 卖一价、11 成交额、12 成交量、
// 15/16 52 周高低、17 日期（2026/11/20）、18 实时报价时间（16:08:36）。
// 港股不返回买卖盘数量，所以 Book 留空；价格缺失或非正则视为无行情，
// 不伪造 0 填充。
func parseHongKongRealtime(fields []string, symbol foundation.Symbol, meta foundation.SourceMeta) (foundation.Quote, bool) {
	if len(fields) < 19 {
		return foundation.Quote{}, false
	}
	price, priceErr := strconv.ParseFloat(strings.TrimSpace(fields[6]), 64)
	if priceErr != nil || math.IsNaN(price) || math.IsInf(price, 0) || price <= 0 {
		return foundation.Quote{}, false
	}
	name := strings.TrimSpace(fields[1])
	if name == "" {
		name = strings.TrimSpace(fields[0])
	}
	open, _ := strconv.ParseFloat(strings.TrimSpace(fields[2]), 64)
	prevClose, _ := strconv.ParseFloat(strings.TrimSpace(fields[3]), 64)
	high, _ := strconv.ParseFloat(strings.TrimSpace(fields[4]), 64)
	low, _ := strconv.ParseFloat(strings.TrimSpace(fields[5]), 64)
	amount, _ := strconv.ParseFloat(strings.TrimSpace(fields[11]), 64)
	volume, _ := strconv.ParseFloat(strings.TrimSpace(fields[12]), 64)
	change, changeErr := strconv.ParseFloat(strings.TrimSpace(fields[7]), 64)
	changePercent, percentErr := strconv.ParseFloat(strings.TrimSpace(fields[8]), 64)
	if changeErr != nil {
		change = price - prevClose
	}
	if percentErr != nil {
		changePercent = 0
		if prevClose != 0 {
			changePercent = change / prevClose * 100
		}
	}
	tradeTime, err := time.ParseInLocation("2006/01/02 15:04:05", strings.TrimSpace(fields[17])+" "+strings.TrimSpace(fields[18]), sinaHongKongLocation)
	if err != nil {
		return foundation.Quote{}, false
	}
	return foundation.Quote{
		Symbol:        symbol.Canonical,
		Volume:        volume,
		Amount:        amount,
		Name:          name,
		Price:         price,
		Open:          open,
		PreviousClose: prevClose,
		High:          high,
		Low:           low,
		Change:        change,
		ChangePercent: changePercent,
		TradeTime:     tradeTime,
		Meta:          meta,
	}, true
}

// Sina level-one quantity fields are shares (not lots). Missing/malformed book
// stays nil; a valid zero ask represents no visible offer, not a missing feed.
func parseRealtimeBook(fields []string) *foundation.QuoteBook {
	if len(fields) <= 21 {
		return nil
	}
	values := make([]float64, 4)
	for i, index := range []int{10, 11, 20, 21} {
		v, err := strconv.ParseFloat(strings.TrimSpace(fields[index]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return nil
		}
		values[i] = v
	}
	for _, i := range []int{0, 2} {
		if math.Trunc(values[i]) != values[i] || values[i] > float64(1<<53) {
			return nil
		}
	}
	if (values[0] > 0 && values[1] <= 0) || (values[2] > 0 && values[3] <= 0) {
		return nil
	}
	return &foundation.QuoteBook{BidQuantity: int(values[0]), BidPrice: values[1], AskQuantity: int(values[2]), AskPrice: values[3]}
}
