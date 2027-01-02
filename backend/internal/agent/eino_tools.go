package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/cloudwego/eino/adk/middlewares/skill"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	einojsonschema "github.com/eino-contrib/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

const (
	einoMaxSkillRefBytes = 64 << 10
	einoMaxWebFetchBytes = 128 << 10
)

var (
	einoHTMLScriptStyleRe = regexp.MustCompile(`(?is)<(?:script|style|noscript)[^>]*>.*?</(?:script|style|noscript)>`)
	einoHTMLTagRe         = regexp.MustCompile(`(?s)<[^>]+>`)
	einoWhitespaceRe      = regexp.MustCompile(`[ \t\r]+`)
	einoMultiNewlineRe    = regexp.MustCompile(`\n{3,}`)
)

// einoSkillEntry holds a discovered enabled SKILL.md ready for Eino's official
// skill middleware (progressive disclosure) and safe reference file lookup.
type einoSkillEntry struct {
	skill.Skill
}

type einoSkillBackend struct {
	byName  map[string]einoSkillEntry
	ordered []skill.FrontMatter
}

func newEinoSkillBackend(skillsDir string, enabledSkills []SkillInfo) *einoSkillBackend {
	backend := &einoSkillBackend{byName: map[string]einoSkillEntry{}}
	enabledSet := map[string]bool{}
	for _, s := range enabledSkills {
		if s.Enabled {
			enabledSet[s.Name] = true
		}
	}
	if len(enabledSet) == 0 || strings.TrimSpace(skillsDir) == "" {
		return backend
	}

	_ = filepath.WalkDir(skillsDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() || entry.Name() != "SKILL.md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		fm, body := parseEinoSkillMarkdown(string(raw), filepath.Base(filepath.Dir(path)))
		if !enabledSet[fm.Name] {
			return nil
		}
		if _, dup := backend.byName[fm.Name]; dup {
			return nil
		}
		absDir, err := filepath.Abs(filepath.Dir(path))
		if err != nil {
			absDir = filepath.Dir(path)
		}
		backend.byName[fm.Name] = einoSkillEntry{
			Skill: skill.Skill{
				FrontMatter:   fm,
				Content:       body,
				BaseDirectory: absDir,
			},
		}
		backend.ordered = append(backend.ordered, fm)
		return nil
	})

	sort.Slice(backend.ordered, func(i, j int) bool {
		return backend.ordered[i].Name < backend.ordered[j].Name
	})
	return backend
}

func (b *einoSkillBackend) List(_ context.Context) ([]skill.FrontMatter, error) {
	out := make([]skill.FrontMatter, len(b.ordered))
	copy(out, b.ordered)
	return out, nil
}

func (b *einoSkillBackend) Get(_ context.Context, name string) (skill.Skill, error) {
	entry, ok := b.byName[strings.TrimSpace(name)]
	if !ok {
		return skill.Skill{}, fmt.Errorf("未找到已启用的 Skill: %s", name)
	}
	return entry.Skill, nil
}

func parseEinoSkillMarkdown(raw, fallbackName string) (skill.FrontMatter, string) {
	fm := skill.FrontMatter{Name: fallbackName}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return fm, strings.TrimSpace(normalized)
	}
	rest := normalized[4:]
	endIdx := strings.Index(rest, "\n---\n")
	endLen := 5
	if endIdx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			endIdx = len(rest) - 4
			endLen = 4
		} else {
			return fm, strings.TrimSpace(normalized)
		}
	}
	header := rest[:endIdx]
	body := strings.TrimSpace(rest[endIdx+endLen:])
	var parsed skill.FrontMatter
	if yaml.Unmarshal([]byte(header), &parsed) == nil {
		if strings.TrimSpace(parsed.Name) != "" {
			fm.Name = strings.TrimSpace(parsed.Name)
		}
		fm.Description = strings.TrimSpace(parsed.Description)
		fm.Context = parsed.Context
		fm.Agent = strings.TrimSpace(parsed.Agent)
		fm.Model = strings.TrimSpace(parsed.Model)
	}
	if fm.Description == "" {
		_, desc := skillFrontmatter(raw)
		fm.Description = desc
	}
	return fm, body
}

// einoSkillReadFileTool allows reading markdown/reference documents bundled
// inside an enabled skill's directory while strictly preventing path traversal.
type einoSkillReadFileTool struct {
	backend *einoSkillBackend
}

func (t *einoSkillReadFileTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "skill_read_file",
		Desc: "读取已启用 Skill 目录中的参考资料文件（例如 references/ 下的 Markdown 文档），只读且仅限该 Skill 目录内。",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"skill_name": {Type: schema.String, Desc: "已启用的 Skill 名称", Required: true},
			"path":       {Type: schema.String, Desc: "相对于该 Skill 根目录的文件路径，例如 references/guide.md", Required: true},
		}),
	}, nil
}

func (t *einoSkillReadFileTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	var args struct {
		SkillName string `json:"skill_name"`
		Path      string `json:"path"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
		return "", fmt.Errorf("解析 skill_read_file 参数失败: %w", err)
	}
	sk, err := t.backend.Get(ctx, args.SkillName)
	if err != nil {
		return "", err
	}
	rel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(args.Path)))
	if rel == "." || rel == "" || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		return "", errors.New("不允许访问 Skill 目录之外的路径")
	}
	target := filepath.Join(sk.BaseDirectory, rel)
	baseWithSep := sk.BaseDirectory + string(filepath.Separator)
	if !strings.HasPrefix(target, baseWithSep) {
		return "", errors.New("不允许访问 Skill 目录之外的路径")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return "", fmt.Errorf("读取 Skill 文件失败: %w", err)
	}
	if len(data) > einoMaxSkillRefBytes {
		return string(data[:einoMaxSkillRefBytes]) + "\n\n[已截断：超过 64KB 读取上限]", nil
	}
	return string(data), nil
}

// --- Official MCP Go SDK Tools (Streamable HTTP & SSE) ---

type einoMCPBundle struct {
	Tools    []tool.BaseTool
	Warnings []string
	sessions []*mcp.ClientSession
}

func (b *einoMCPBundle) Close() {
	if b == nil {
		return
	}
	for _, sess := range b.sessions {
		_ = sess.Close()
	}
	b.sessions = nil
}

type einoHeaderRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
}

func (rt *einoHeaderRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range rt.headers {
		if strings.TrimSpace(k) != "" && v != "" && clone.Header.Get(k) == "" {
			clone.Header.Set(k, v)
		}
	}
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func loadEinoMCPTools(ctx context.Context, servers []MCPServerInfo) *einoMCPBundle {
	bundle := &einoMCPBundle{}
	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		transportKind := strings.ToLower(strings.TrimSpace(srv.Transport))
		if transportKind == "stdio" {
			bundle.Warnings = append(bundle.Warnings, fmt.Sprintf("MCP 服务 %s 为本地 stdio 模式，Eino 纯 Go/移动端运行时暂不支持本地子进程 MCP", srv.Name))
			continue
		}
		endpoint := strings.TrimSpace(srv.URL)
		if endpoint == "" {
			continue
		}
		connectTimeout := 15 * time.Second
		if srv.ConnectTimeout > 0 {
			connectTimeout = time.Duration(srv.ConnectTimeout) * time.Second
		}
		callTimeout := 45 * time.Second
		if srv.Timeout > 0 {
			callTimeout = time.Duration(srv.Timeout) * time.Second
		}

		httpClient := &http.Client{
			Transport: &einoHeaderRoundTripper{base: http.DefaultTransport, headers: srv.Headers},
		}
		var transport mcp.Transport
		switch transportKind {
		case "sse":
			transport = &mcp.SSEClientTransport{Endpoint: endpoint, HTTPClient: httpClient}
		default:
			transport = &mcp.StreamableClientTransport{
				Endpoint:             endpoint,
				HTTPClient:           httpClient,
				DisableStandaloneSSE: true,
			}
		}

		client := mcp.NewClient(&mcp.Implementation{Name: "easy-stock-eino", Version: "1.0.0"}, nil)
		connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
		session, err := client.Connect(connectCtx, transport, nil)
		cancel()
		if err != nil {
			bundle.Warnings = append(bundle.Warnings, fmt.Sprintf("连接 MCP 服务 %s 失败: %v", srv.Name, err))
			continue
		}

		listCtx, listCancel := context.WithTimeout(ctx, connectTimeout)
		listed, err := session.ListTools(listCtx, &mcp.ListToolsParams{})
		listCancel()
		if err != nil {
			_ = session.Close()
			bundle.Warnings = append(bundle.Warnings, fmt.Sprintf("读取 MCP 服务 %s 工具列表失败: %v", srv.Name, err))
			continue
		}

		bundle.sessions = append(bundle.sessions, session)
		for _, mt := range listed.Tools {
			if mt == nil || strings.TrimSpace(mt.Name) == "" {
				continue
			}
			bundle.Tools = append(bundle.Tools, &einoMCPTool{
				serverName:  srv.Name,
				session:     session,
				mcpTool:     mt,
				callTimeout: callTimeout,
			})
		}
	}
	return bundle
}

type einoMCPTool struct {
	serverName  string
	session     *mcp.ClientSession
	mcpTool     *mcp.Tool
	callTimeout time.Duration
}

func (t *einoMCPTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	info := &schema.ToolInfo{
		Name: t.mcpTool.Name,
		Desc: t.mcpTool.Description,
	}
	if t.mcpTool.InputSchema != nil {
		if raw, err := json.Marshal(t.mcpTool.InputSchema); err == nil {
			var js einojsonschema.Schema
			if json.Unmarshal(raw, &js) == nil {
				info.ParamsOneOf = schema.NewParamsOneOfByJSONSchema(&js)
			}
		}
	}
	if info.ParamsOneOf == nil {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{})
	}
	return info, nil
}

func (t *einoMCPTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	args := map[string]any{}
	if trimmed := strings.TrimSpace(argumentsInJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &args); err != nil {
			return "", fmt.Errorf("解析 MCP 工具 %s 参数失败: %w", t.mcpTool.Name, err)
		}
	}
	callCtx, cancel := context.WithTimeout(ctx, t.callTimeout)
	defer cancel()
	result, err := t.session.CallTool(callCtx, &mcp.CallToolParams{
		Name:      t.mcpTool.Name,
		Arguments: args,
	})
	if err != nil {
		return "", fmt.Errorf("调用 MCP 工具 %s (%s) 失败: %w", t.mcpTool.Name, t.serverName, err)
	}
	if result == nil {
		return "", nil
	}
	parts := make([]string, 0, len(result.Content))
	for _, content := range result.Content {
		switch c := content.(type) {
		case *mcp.TextContent:
			if c != nil && c.Text != "" {
				parts = append(parts, c.Text)
			}
		default:
			if raw, marshalErr := json.Marshal(content); marshalErr == nil {
				parts = append(parts, string(raw))
			}
		}
	}
	text := strings.Join(parts, "\n")
	if text == "" && result.StructuredContent != nil {
		if raw, marshalErr := json.Marshal(result.StructuredContent); marshalErr == nil {
			text = string(raw)
		}
	}
	if result.IsError {
		if text == "" {
			text = "MCP 工具返回错误"
		}
		return "", errors.New(text)
	}
	return text, nil
}

// --- Built-in Safe Web Fetch Tool (for pure-Go web toolset on mobile) ---

type einoWebFetchTool struct {
	httpClient *http.Client
}

func newEinoWebFetchTool() *einoWebFetchTool {
	return &einoWebFetchTool{
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("重定向次数过多")
				}
				return validatePublicWebURL(req.URL)
			},
		},
	}
}

func (t *einoWebFetchTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "web_fetch",
		Desc: "抓取公开 HTTPS 网页正文内容（自动去标签并截断长度），仅用于读取公开公告、新闻与研究资料。",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"url": {Type: schema.String, Desc: "需要抓取的公开 HTTPS 网址", Required: true},
		}),
	}, nil
}

func (t *einoWebFetchTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	var args struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
		return "", fmt.Errorf("解析 web_fetch 参数失败: %w", err)
	}
	parsed, err := url.Parse(strings.TrimSpace(args.URL))
	if err != nil {
		return "", errors.New("网址格式无效")
	}
	if err := validatePublicWebURL(parsed); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; easy-stock-eino/1.0)")
	req.Header.Set("Accept", "text/html, text/plain, application/json;q=0.9")
	resp, err := t.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求网页失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("网页返回 HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, einoMaxWebFetchBytes))
	if err != nil {
		return "", err
	}
	text := string(raw)
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		text = stripHTMLText(text)
	}
	if len(text) > 24000 {
		text = text[:24000] + "\n...[已截断]"
	}
	return text, nil
}

func validatePublicWebURL(u *url.URL) error {
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") {
		return errors.New("仅允许访问 HTTP/HTTPS 公开网址")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") {
		return errors.New("禁止访问本机或内网地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return errors.New("禁止访问本机或内网 IP")
		}
	}
	return nil
}

func stripHTMLText(htmlText string) string {
	cleaned := einoHTMLScriptStyleRe.ReplaceAllString(htmlText, "\n")
	cleaned = einoHTMLTagRe.ReplaceAllString(cleaned, " ")
	cleaned = einoWhitespaceRe.ReplaceAllString(cleaned, " ")
	cleaned = einoMultiNewlineRe.ReplaceAllString(cleaned, "\n\n")
	return strings.TrimSpace(cleaned)
}
