package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"easy-stock/backend/internal/appsettings"
	xhtml "golang.org/x/net/html"
)

const XSource = "x"

var (
	xHandlePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{1,15}$`)
	xStatusPattern = regexp.MustCompile(`^/([a-zA-Z0-9_]{1,15}|i/web)/status/([1-9][0-9]{0,18})(?:/(?:photo|video)/[1-9][0-9]*)?/?$`)
)

func IsXStatusURL(raw string) bool {
	_, _, err := parseXStatus(raw)
	return err == nil
}

func isXHost(host string) bool {
	switch strings.ToLower(host) {
	case "x.com", "www.x.com", "mobile.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
		return true
	default:
		return false
	}
}

func parseXURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || !isXHost(parsed.Host) || parsed.User != nil {
		return nil, errors.New("请输入有效的 X 或 Twitter 链接")
	}
	return parsed, nil
}

func parseXStatus(raw string) (handle, id string, err error) {
	parsed, err := parseXURL(raw)
	if err != nil {
		return "", "", err
	}
	match := xStatusPattern.FindStringSubmatch(parsed.Path)
	if match == nil {
		return "", "", errors.New("请输入具体的 X 帖子链接（包含 /status/）")
	}
	handle = strings.ToLower(match[1])
	if handle == "i" || handle == "i/web" {
		handle = ""
	}
	return handle, match[2], nil
}

func xStatusURL(handle, id string) string {
	return "https://x.com/" + firstNonEmpty(handle, "i/web") + "/status/" + id
}

func xSubscriptionHandle(input string) (string, error) {
	handle := strings.TrimPrefix(input, "@")
	if strings.Contains(input, "://") {
		parsed, err := parseXURL(input)
		if err != nil {
			return "", err
		}
		handle = strings.TrimSuffix(strings.TrimPrefix(parsed.Path, "/"), "/")
	}
	if !xHandlePattern.MatchString(handle) {
		return "", errors.New("请输入 X 账号 handle（如 @XDevelopers）或作者主页链接")
	}
	return strings.ToLower(handle), nil
}

func (i *Importer) importX(ctx context.Context, statusURL string) (Post, error) {
	handle, id, err := parseXStatus(statusURL)
	if err != nil {
		return Post{}, err
	}
	endpoint := "https://publish.x.com/oembed?" + url.Values{
		"url":         {xStatusURL(handle, id)},
		"omit_script": {"true"},
		"hide_thread": {"true"},
		"dnt":         {"true"},
	}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Post{}, err
	}
	resp, err := i.httpClient.Do(req)
	if err != nil {
		return Post{}, fmt.Errorf("读取 X 公开帖子失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Post{}, fmt.Errorf("X 公开嵌入返回 HTTP %d，请确认帖子可访问", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArticleBytes+1))
	if err != nil {
		return Post{}, fmt.Errorf("读取 X 公开帖子: %w", err)
	}
	var embed struct {
		URL        string `json:"url"`
		AuthorName string `json:"author_name"`
		HTML       string `json:"html"`
	}
	if len(body) > maxArticleBytes || json.Unmarshal(body, &embed) != nil {
		return Post{}, errors.New("X 公开嵌入返回格式无效")
	}
	handle, returnedID, err := parseXStatus(embed.URL)
	if err != nil || returnedID != id || handle == "" {
		return Post{}, errors.New("X 公开嵌入返回的帖子与原链接不符")
	}
	publishedAt, err := xSnowflakeTime(id)
	if err != nil {
		return Post{}, err
	}
	content, err := xEmbedText(embed.HTML, id)
	if err != nil {
		return Post{}, err
	}
	return newXPost(handle, id, embed.AuthorName, content, publishedAt)
}

func xSnowflakeTime(id string) (time.Time, error) {
	const xEpochMillis = 1288834974657
	value, err := strconv.ParseInt(id, 10, 64)
	if err != nil || value < 1<<42 {
		return time.Time{}, errors.New("无法从这条 X 帖子的编号确认发布时间")
	}
	publishedAt := time.UnixMilli((value >> 22) + xEpochMillis)
	if publishedAt.After(time.Now().Add(time.Minute)) {
		return time.Time{}, errors.New("X 帖子编号中的发布时间无效")
	}
	return publishedAt, nil
}

func xEmbedText(markup, id string) (string, error) {
	doc, err := xhtml.Parse(strings.NewReader(markup))
	if err != nil {
		return "", err
	}
	var content strings.Builder
	var truncated bool
	var walk func(*xhtml.Node, bool, bool)
	walk = func(node *xhtml.Node, inQuote, inText bool) {
		if node.Type == xhtml.ElementNode {
			switch node.Data {
			case "script", "style":
				return
			case "blockquote":
				inQuote = true
			case "p":
				inText = inQuote
				if inText && content.Len() > 0 {
					content.WriteString("\n\n")
				}
			case "br":
				if inText {
					content.WriteByte('\n')
				}
			case "a":
				if inText {
					for _, attr := range node.Attr {
						if attr.Key == "href" {
							_, linkedID, _ := parseXStatus(attr.Val)
							truncated = truncated || linkedID == id
						}
					}
				}
			}
		}
		if inText && node.Type == xhtml.TextNode {
			content.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inQuote, inText)
		}
	}
	walk(doc, false, false)
	if truncated {
		return "", errors.New("X 公开嵌入只返回了部分正文")
	}
	return strings.TrimSpace(content.String()), nil
}

func newXPost(handle, id, name, body string, publishedAt time.Time) (Post, error) {
	body = strings.TrimSpace(body)
	if body == "" || publishedAt.IsZero() || publishedAt.After(time.Now().Add(time.Minute)) {
		return Post{}, errors.New("X 帖子缺少可核对的文字正文或发布时间")
	}
	if len([]rune(body)) > 50000 {
		return Post{}, errors.New("X 帖子的文字正文超过可归档长度")
	}
	author := "@" + handle
	if name = strings.TrimSpace(name); name != "" && !strings.EqualFold(strings.TrimPrefix(name, "@"), handle) {
		author = truncateRunes(name, 100) + " (@" + handle + ")"
	}
	post := newPost(XSource, xStatusURL(handle, id), author, truncateRunes(strings.Join(strings.Fields(body), " "), 76), body, "", publishedAt)
	post.ID = stableID(XSource + "\n" + id)
	post.ExternalID = id
	post.AuthorID = stableID(XSource + "\n" + handle)[:24]
	return post, nil
}

func xAnalysisTags(values []string) []string {
	tags := make([]string, 0, min(len(values), 10))
	for _, value := range uniqueStrings(values) {
		if len([]rune(value)) <= 64 {
			tags = append(tags, value)
		}
		if len(tags) == 10 {
			break
		}
	}
	return tags
}

func (a *Automation) XBrowserAvailable() bool {
	return a.xBridgeURL != "" && a.xBridgeToken != ""
}

func (a *Automation) addXSubscription(ctx context.Context, input, name, configID string) (Subscription, error) {
	handle, err := xSubscriptionHandle(input)
	if err != nil {
		return Subscription{}, err
	}
	profile, err := a.profileFor(XSource, configID)
	if err != nil {
		return Subscription{}, err
	}
	return a.store.UpsertSubscription(ctx, Subscription{
		Source: XSource, Name: firstNonEmpty(name, "@"+handle), HomepageURL: "https://x.com/" + handle,
		ExternalID: handle, ConfigID: profile.ID, Enabled: true, LastStatus: "pending",
	})
}

func (a *Automation) ImportXWithBrowser(ctx context.Context, rawURL string) (Post, error) {
	handle, id, err := parseXStatus(rawURL)
	if err != nil {
		return Post{}, err
	}
	if a.XBrowserAvailable() && a.settings != nil {
		for _, profile := range a.settings.Snapshot().ReviewAutomation.Profiles {
			if profile.Source == XSource && profile.Enabled && a.BrowserAuthReady(profile.ID, XSource) {
				posts, err := a.collectX(ctx, profile, xStatusURL(handle, id), "", id)
				if err != nil {
					return Post{}, err
				}
				return posts[0], nil
			}
		}
	}
	return Post{}, errors.New("请在桌面设置中启用 X 采集配置并登录")
}

func (a *Automation) collectX(ctx context.Context, profile appsettings.ReviewSourceProfile, target, handle, id string) ([]Post, error) {
	collection, err := a.collectFromBrowserBridge(ctx, Subscription{Source: XSource, HomepageURL: target}, profile, a.xBridgeURL, a.xBridgeToken)
	if err != nil {
		return nil, err
	}
	if collection.Error != "" {
		return nil, errors.New(collection.Error)
	}
	posts := make([]Post, 0, 5)
	seen := make(map[string]bool)
	for _, article := range collection.Articles {
		if len(posts) >= 5 {
			break
		}
		author, postID, linkErr := parseXStatus(article.OriginalURL)
		published, dateErr := time.Parse(time.RFC3339, article.PublishedAt)
		if linkErr != nil || dateErr != nil || author == "" || (handle != "" && author != handle) || (id != "" && id != postID) || seen[postID] {
			continue
		}
		post, err := newXPost(author, postID, article.AuthorName, article.ContentText, published)
		if err == nil {
			posts = append(posts, post)
			seen[postID] = true
		}
	}
	if len(posts) == 0 && (id != "" || len(collection.Articles) > 0) {
		return nil, errors.New("内置浏览器没有读取到可核对的 X 帖子")
	}
	return posts, nil
}

func (a *Automation) syncXUnlocked(ctx context.Context, sub Subscription, profile appsettings.ReviewSourceProfile) SyncResult {
	result := SyncResult{SubscriptionID: sub.ID}
	importedIDs, err := a.archiveXPosts(ctx, sub, profile, &result)
	status := "ok"
	if err != nil {
		status = "error"
		result.Error = err.Error()
	}
	if err := a.store.SetSubscriptionSync(ctx, sub.ID, status, result.Error, a.nextRun(profile)); err != nil && result.Error == "" {
		result.Error = err.Error()
	}
	if profile.AutoAnalyze && a.prompter != nil && result.Error == "" {
		for _, id := range importedIDs {
			if analyzed, err := a.AnalyzePost(ctx, id); err == nil && !analyzed.AIAnalyzedAt.IsZero() {
				result.Analyzed++
			}
		}
	}
	return result
}

func (a *Automation) archiveXPosts(ctx context.Context, sub Subscription, profile appsettings.ReviewSourceProfile, result *SyncResult) ([]string, error) {
	if !a.XBrowserAvailable() || !a.BrowserAuthReady(profile.ID, XSource) {
		return nil, errors.New("请在桌面设置中启用 X 采集配置并登录后再同步")
	}
	posts, err := a.collectX(ctx, profile, sub.HomepageURL, sub.ExternalID, "")
	if err != nil {
		return nil, err
	}
	result.Found = len(posts)
	var importedIDs []string
	for _, post := range posts {
		if _, err := a.store.GetPost(ctx, post.ID); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		stored, err := a.store.UpsertPost(ctx, post)
		if err != nil {
			return nil, err
		}
		result.Imported++
		importedIDs = append(importedIDs, stored.ID)
	}
	return importedIDs, nil
}
