package review

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"easy-stock/backend/internal/agent"
	"easy-stock/backend/internal/appsettings"
)

const testXPostID = "1228393702244134912"

func TestXPublicImportPreservesEvidence(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if req.URL.Host != "publish.x.com" || req.URL.Path != "/oembed" || q.Get("url") != "https://x.com/twitterdev/status/"+testXPostID || q.Get("omit_script") != "true" {
			t.Fatalf("unexpected embed request: %s", req.URL)
		}
		body := `{"url":"https://x.com/XDevelopers/status/1228393702244134912","author_name":"Market Desk","html":"<blockquote><p>Chip demand &amp; rates<br>Watching <a href='https://x.com/search?q=NVDA'>$NVDA</a>.</p> — credit</blockquote><script>alert(1)</script>"}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})}
	post, err := NewImporter(client).ImportURL(t.Context(), "https://mobile.twitter.com/TwitterDev/status/"+testXPostID+"/photo/1?s=20#share")
	if err != nil {
		t.Fatal(err)
	}
	if post.Source != XSource || post.AuthorName != "Market Desk (@xdevelopers)" || post.ContentText != "Chip demand & rates\nWatching $NVDA." ||
		post.OriginalURL != "https://x.com/xdevelopers/status/"+testXPostID || post.ExternalID != testXPostID ||
		post.PublishedAt.Format(time.RFC3339Nano) != "2020-02-14T19:00:55.723Z" {
		t.Fatalf("unexpected archived post: %+v", post)
	}
}

func TestXImportRejectsNonPostAndIncompleteEmbed(t *testing.T) {
	for _, link := range []string{"https://x.com/market", "https://x.com.evil.invalid/market/status/20", "https://x.com:8443/market/status/20", "https://user@x.com/market/status/20"} {
		if IsXStatusURL(link) {
			t.Fatalf("accepted invalid link %q", link)
		}
	}
	for _, fixture := range []struct {
		name, returned, body, wantError string
	}{
		{"different ID", "20", "<p>other post</p>", "与原链接不符"},
		{"missing body", testXPostID, "", "缺少可核对"},
		{"truncated", testXPostID, "<p>Preview <a href='https://x.com/market/status/" + testXPostID + "'>Show more</a></p>", "部分正文"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				body, _ := json.Marshal(map[string]string{"url": "https://x.com/market/status/" + fixture.returned, "html": "<blockquote>" + fixture.body + "</blockquote>"})
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body))), Request: req}, nil
			})}
			if _, err := NewImporter(client).ImportURL(t.Context(), "https://x.com/market/status/"+testXPostID); err == nil || !strings.Contains(err.Error(), fixture.wantError) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

type xTestPrompter struct {
	options agent.PromptOptions
}

func (p *xTestPrompter) Prompt(ctx context.Context, prompt string) (agent.PromptResult, error) {
	return p.PromptWithOptions(ctx, prompt, agent.PromptOptions{})
}

func (p *xTestPrompter) PromptWithOptions(_ context.Context, _ string, options agent.PromptOptions) (agent.PromptResult, error) {
	p.options = options
	return agent.PromptResult{Content: `{"summary":"作者跟踪利率与芯片需求","key_points":["需求增加"],"outlook":"未明确","related_stocks":["NVDA"],"related_themes":["半导体"]}`}, nil
}

func TestXSubscriptionSchedulerArchiveAndAnalysis(t *testing.T) {
	ctx := t.Context()
	store, err := OpenStore(filepath.Join(t.TempDir(), "reviews.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := appsettings.Open("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(func(values *appsettings.Values) error {
		values.ReviewAutomation.Profiles = append(values.ReviewAutomation.Profiles, appsettings.ReviewSourceProfile{
			ID: "x-personal", Source: XSource, Enabled: true, SyncHour: 8, AutoAnalyze: true,
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			ProfileID string `json:"profile_id"`
			URL       string `json:"homepage_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.ProfileID != "x-personal" ||
			r.URL.Path != "/v1/x/collect" || r.Header.Get("X-A-Stock-Browser-Token") != "x-test-token" {
			t.Errorf("unexpected bridge request %s: %+v, %v", r.URL, input, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if input.URL != "https://x.com/market" && input.URL != "https://x.com/market/status/"+testXPostID {
			t.Errorf("unexpected bridge target %q", input.URL)
		}
		_, _ = io.WriteString(w, `{"ok":true,"data":{"articles":[
			{"author_name":"Market Desk","original_url":"https://x.com/Market/status/1228393702244134912","content_text":"Watching $NVDA and rates.","published_at":"2020-02-14T19:00:55Z"},
			{"author_name":"another account","original_url":"https://x.com/Other/status/1228393702244134913","content_text":"Unrelated","published_at":"2020-02-14T19:00:56Z"},
			{"author_name":"Market Desk","original_url":"https://x.com/Market/status/1228393702244134914","content_text":"Missing a timestamp"}
		]}}`)
	}))
	defer bridge.Close()
	t.Setenv("A_STOCK_BROWSER_STATE_DIR", t.TempDir())
	t.Setenv("A_STOCK_X_BROWSER_BRIDGE_URL", bridge.URL)
	t.Setenv("A_STOCK_X_BROWSER_BRIDGE_TOKEN", "x-test-token")
	prompter := &xTestPrompter{}
	automation := NewAutomation(store, nil, settings, bridge.Client(), prompter)
	statePath := automation.browserStatePath("x-personal", XSource)
	if err := os.MkdirAll(filepath.Dir(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte(`{"cookies":[{"domain":".x.com","name":"auth_token","value":"1","expires":-1}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sub, err := automation.AddSubscription(ctx, XSource, "@Market", "", "x-personal")
	if err != nil {
		t.Fatal(err)
	}
	same, err := automation.AddSubscription(ctx, XSource, "https://twitter.com/MARKET/?src=profile", "", "x-personal")
	if err != nil || same.ID != sub.ID || sub.Name != "@market" {
		t.Fatalf("subscription deduplication: %+v, %v", same, err)
	}
	results := automation.syncDue(ctx)
	if len(results) != 1 || results[0].Error != "" || results[0].Found != 1 || results[0].Imported != 1 || results[0].Analyzed != 1 || !prompter.options.DisableTools {
		t.Fatalf("due sync = %+v, model options = %+v", results, prompter.options)
	}
	saved, err := store.GetSubscription(ctx, sub.ID)
	if err != nil || saved.LastStatus != "ok" || saved.LastSyncAt.IsZero() || !saved.NextSyncAt.After(time.Now()) || saved.NextSyncAt.In(time.Local).Hour() != 8 {
		t.Fatalf("next scheduled sync = %+v, %v", saved, err)
	}
	if due := automation.syncDue(ctx); len(due) != 0 {
		t.Fatalf("ran before next sync: %+v", due)
	}
	result := automation.SyncOne(ctx, sub.ID)
	if result.Error != "" || result.Found != 1 || result.Imported != 0 {
		t.Fatalf("second sync = %+v", result)
	}
	for _, q := range []string{"rates", "NVDA", "半导体"} {
		posts, total, err := store.ListPosts(ctx, Query{Source: XSource, Keyword: q})
		if total != 1 || err != nil || len(posts) != 1 || posts[0].AISummary == "" {
			t.Fatalf("search %q: total=%d, posts=%+v, err=%v", q, total, posts, err)
		}
	}
	post, err := automation.ImportXWithBrowser(ctx, "https://twitter.com/market/status/"+testXPostID)
	if err != nil || post.ExternalID != testXPostID {
		t.Fatalf("single-post fallback = %+v, %v", post, err)
	}
	post.OriginalURL = "https://x.com/renamed/status/" + testXPostID
	post, err = store.UpsertPost(ctx, post)
	if err != nil || post.AISummary == "" || len(post.RelatedThemes) != 1 {
		t.Fatalf("re-import erased analysis or created duplicate: %+v, %v", post, err)
	}
	posts, err := store.ListPostsBetween(ctx, post.PublishedAt.Add(-time.Hour), post.PublishedAt.Add(time.Hour), 10)
	if err != nil || len(posts) != 1 {
		t.Fatalf("summary window posts = %+v, %v", posts, err)
	}
	groups := dailySummaryAuthorGroups(posts)
	articles, evidence := authorSummaryInputs(groups[0])
	if len(evidence) != 1 || evidence[0].URL != post.OriginalURL || evidence[0].Source != XSource || articles[0].Content != post.ContentText {
		t.Fatalf("summary evidence = %+v, articles = %+v", evidence, articles)
	}
	if err := os.Remove(statePath); err != nil {
		t.Fatal(err)
	}
	if result = automation.SyncOne(ctx, sub.ID); !strings.Contains(result.Error, "登录") {
		t.Fatalf("sync without login = %+v", result)
	}
}
