package tradermodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// BuildXueZongPlaybookPrompt constructs a strict, fact-grounded 9-step structural synthesis prompt
// for the XueZong multi-cycle framework + market breadth overlay.
func BuildXueZongPlaybookPrompt(analysis XueZongMarketAnalysis) (string, error) {
	// Trim raw chart bars to keep the prompt compact and focused on deterministic structural facts.
	compact := struct {
		Symbol         string             `json:"symbol"`
		Name           string             `json:"name"`
		Role           string             `json:"role"`
		SessionPhase   string             `json:"session_phase"`
		LatestPrice    float64            `json:"latest_price"`
		DailyChangePct float64            `json:"daily_change_pct"`
		Group1         []CycleSnapshot    `json:"group1"`
		Group2         []CycleSnapshot    `json:"group2"`
		Confluences    []ConfluenceZone   `json:"confluences"`
		Fibonacci      *SwingFibonacci    `json:"fibonacci,omitempty"`
		Transmissions  []TransmissionItem `json:"transmissions"`
		Discipline     DisciplinePlan     `json:"discipline"`
		Breadth        BreadthOverlay     `json:"breadth"`
	}{
		Symbol:         analysis.Symbol,
		Name:           analysis.Name,
		Role:           analysis.Role,
		SessionPhase:   analysis.SessionPhase,
		LatestPrice:    analysis.LatestPrice,
		DailyChangePct: analysis.DailyChangePct,
		Group1:         analysis.Group1,
		Group2:         analysis.Group2,
		Confluences:    analysis.Confluences,
		Fibonacci:      analysis.Fibonacci,
		Transmissions:  analysis.Transmissions,
		Discipline:     analysis.Discipline,
		Breadth:        analysis.Breadth,
	}

	raw, err := json.MarshalIndent(compact, "", "  ")
	if err != nil {
		return "", err
	}

	prompt := fmt.Sprintf(`你是 A 股多周期结构推演助手，严格按照「学总（反诈先锋）多周期技术体系 + 市场宽度过滤层」对以下已计算完毕的客观盘面快照做九步结构化推演。

【铁律与边界】
1. 两组并行周期严禁混排：第一组（3F—15F—60F—日—周—月—季）与第二组（1F—5F—30F—120F—双日—双周—双月）必须各自独立使用 N / N-1 / N+2 关系。
2. 六态含义：+3极强、+2强、+1中性偏强、-1中性偏弱、-2弱、-3极弱；强弱指结构稳定性/延续性而非涨跌幅。
3. 方向铁律：极强(+3)不做空，极弱(-3)不做多；确认态(confirmed)与盘中态(live)必须严格区分，严禁用盘中闪烁态覆盖已收盘确认态。
4. 保护与背离联动：存在 N+2 极态保护或主涨/主跌段且 N-1 中轨未有效跌破时，背离标记为“受保护暂无效”，不得误判为见顶/见底反转。
5. 事实与数据边界：只能引用下方 JSON 中的数值与状态，不得编造任何点位、两融/北向/场外资金数据或新闻；缺失项必须如实写入 data_gaps。
6. 合规底线：只输出条件化推演（“如果…则…”）、确认信号与失效锚点，绝不做“必涨/必跌”点位预测，不推荐具体个股，不承诺胜率。

【九步推演内化流程】
(1) 确认主导周期组与大中小级别六态 → (2) 识别极强/极弱保护锚与首触/首压位置 → (3) 核验 MA20 4根有效跌破/长阴穿带与传导/跳级 → (4) 核验背离保护状态与拒绝死叉/金叉 → (5) 定位联合支撑带/联合压力带与斐波那契参考 → (6) 叠加市场宽度/温度/情绪过滤指数失真 → (7) 构建强/中性/弱三情景「如果…则…」推演 → (8) 提炼可执行观察纪律 → (9) 明确数据缺口与研究声明。

【严格输出格式】
只返回一个 JSON 对象，不要包含 markdown 代码块标记以外的任何解释文字，字段结构如下：
{
  "headline": "一句话核心结构结论（35字以内，含主导周期与方向边界）",
  "cycle_positioning": "120字以内，说明第一组与第二组哪组主导、大中小三层六态定位及盘中/收盘态差异",
  "core_conflict": "120字以内，指出当前多空最关键的结构矛盾（如保护与背离、传导与跳级、中轨与MA55博弈）",
  "breadth_synthesis": "100字以内，结合全市场涨跌宽度、市场温度、情绪周期判断是否存在指数强于个股或反之的失真",
  "scenarios": [
    {
      "name": "强情景",
      "trigger": "如果...",
      "expectation": "则...",
      "confirmation": "明确收盘/量价确认条件",
      "invalidation": "明确失效价位或均线破位条件",
      "posture": "仓位与节奏姿态建议",
      "key_levels": ["关键参考位1", "关键参考位2"]
    },
    {
      "name": "中性情景",
      "trigger": "如果...",
      "expectation": "则...",
      "confirmation": "...",
      "invalidation": "...",
      "posture": "...",
      "key_levels": ["..."]
    },
    {
      "name": "弱情景",
      "trigger": "如果...",
      "expectation": "则...",
      "confirmation": "...",
      "invalidation": "...",
      "posture": "...",
      "key_levels": ["..."]
    }
  ],
  "execution_rules": ["3到5条简短明确的操作/观察纪律，含禁止项与触发锚"],
  "data_gaps": ["列出本快照未覆盖的数据缺口，例如两融、场外杠杆、部分周期样本不足等"]
}

【输入盘面结构快照 JSON】
%s`, string(raw))

	return prompt, nil
}

// ParseXueZongPlaybook parses and validates the LLM JSON response into a typed XueZongAIPlaybook.
func ParseXueZongPlaybook(raw string, symbol, name, model string, now time.Time) (*XueZongAIPlaybook, error) {
	cleaned := extractJSONBlock(raw)
	if cleaned == "" {
		return nil, errors.New("AI 返回内容中未找到有效 JSON 对象")
	}
	var pb XueZongAIPlaybook
	if err := json.Unmarshal([]byte(cleaned), &pb); err != nil {
		return nil, fmt.Errorf("解析 AI 九步推演 JSON 失败: %w", err)
	}
	pb.Headline = strings.TrimSpace(pb.Headline)
	pb.CyclePositioning = strings.TrimSpace(pb.CyclePositioning)
	pb.CoreConflict = strings.TrimSpace(pb.CoreConflict)
	pb.BreadthSynthesis = strings.TrimSpace(pb.BreadthSynthesis)
	if pb.Headline == "" || len(pb.Scenarios) == 0 {
		return nil, errors.New("AI 推演结果缺少核心结论或三情景推演")
	}
	pb.Symbol = symbol
	pb.Name = name
	pb.Model = strings.TrimSpace(model)
	pb.GeneratedAt = now.Format(time.RFC3339)
	pb.Disclaimer = DefaultDisclaimer
	if len(pb.DataGaps) == 0 {
		pb.DataGaps = []string{"两融细项、场外杠杆与北向资金实时净买未纳入本快照，未作推演臆造。"}
	}
	return &pb, nil
}

func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if start := strings.Index(s, "```json"); start >= 0 {
		s = s[start+len("```json"):]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	} else if start := strings.Index(s, "```"); start >= 0 {
		s = s[start+len("```"):]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	first := strings.IndexByte(s, '{')
	last := strings.LastIndexByte(s, '}')
	if first < 0 || last <= first {
		return ""
	}
	return strings.TrimSpace(s[first : last+1])
}
