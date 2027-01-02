package org.easystock.core.backend

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import java.net.URLEncoder

// --- Cockpit Patrol & Temperature ---

data class MarketTemperatureView(
    val value: Double,
    val sampleCount: Int,
    val up: Int,
    val down: Int,
    val flat: Int,
    val upPercent: Double,
    val medianChangePercent: Double,
    val sessionStatus: String,
    val tradeDate: String,
    val warning: String,
)

data class EmotionScoresView(
    val heat: Double,
    val profit: Double,
    val structure: Double,
    val total: Double,
)

data class CockpitFactsSnapshot(
    val phase: String,
    val temperature: MarketTemperatureView?,
    val emotionScore: Double?,
    val emotionPhase: String,
    val emotionScores: EmotionScoresView?,
    val limitUp: Int,
    val limitDown: Int,
    val broken: Int,
    val maxStreak: Int,
)

data class CockpitBriefItem(
    val id: String,
    val phase: String,
    val sessionDate: String,
    val label: String,
    val status: String,
    val narrativeStatus: String,
    val narrative: String,
    val caveat: String,
    val unverifiedNumbers: List<String>,
    val error: String,
    val startedAt: String,
)

data class CockpitStatusSnapshot(
    val autoPatrolEnabled: Boolean,
    val intervalMinutes: Int,
    val phase: String,
    val running: Boolean,
    val aiAvailable: Boolean,
    val nextRunLabel: String,
)

// --- Emotion Cycle & Ladder Mainline AI ---

data class EmotionHistoryPoint(
    val tradeDate: String,
    val score: Double,
    val phase: String,
    val heat: Double,
    val profit: Double,
    val structure: Double,
    val limitUp: Int,
    val limitDown: Int,
    val broken: Int,
    val finalBreakRate: Double,
    val maxStreak: Int,
    val prevLimitUpReturn: Double,
)

data class EmotionHistorySnapshot(
    val points: List<EmotionHistoryPoint>,
    val latest: EmotionHistoryPoint?,
    val intradayStatus: String,
    val intradaySummary: String,
    val intradayScore: Double?,
    val intradaySealRate: Double,
)

data class MainlineRoleRef(
    val roleLabel: String,
    val symbol: String,
    val name: String,
    val note: String,
)

data class MainlineThemeAI(
    val name: String,
    val tier: String,
    val lifecycle: String,
    val catalystGrade: String,
    val catalystSummary: String,
    val thesis: String,
    val roles: List<MainlineRoleRef>,
    val strengthenSignals: List<String>,
    val invalidationSignals: List<String>,
)

data class LadderMainlineAIView(
    val tradeDate: String,
    val status: String,
    val regimeLabel: String,
    val headline: String,
    val confidence: String,
    val rotationWatch: String,
    val caveat: String,
    val error: String,
    val mainlines: List<MainlineThemeAI>,
)

data class LadderThemeAIResultView(
    val symbol: String,
    val status: String,
    val themes: List<String>,
    val reason: String,
    val confidence: String,
    val error: String,
)

// --- Intraday & Daily Resonance Algorithm ---

data class ResonanceCandidateItem(
    val symbol: String,
    val name: String,
    val instrumentType: String,
    val industry: String,
    val latestPrice: Double,
    val changePercent: Double,
    val sessionScore: Int,
    val signedCorr: Double,
    val excessCorr: Double,
    val role: String,
    val roleKey: String,
    val lagMinutes: Int,
    val asymmetryLabel: String,
    val volumeStatus: String,
    val priceSync: Int,
    val elasticityScore: Int,
    val leadLagScore: Int,
    val volumeSync: Int,
    val sharedThemes: List<String>,
)

data class ResonanceScanSnapshot(
    val targetSymbol: String,
    val targetName: String,
    val targetChangePct: Double,
    val scope: String,
    val scanMode: String,
    val universeCount: Int,
    val computeMs: Long,
    val note: String,
    val items: List<ResonanceCandidateItem>,
    val seesawItems: List<ResonanceCandidateItem>,
)

// --- Abnormal Monitor, Calculator & Radar ---

data class AbnormalWindowItem(
    val key: String,
    val label: String,
    val dev: Double,
    val threshold: Double,
    val direction: String,
    val progress: Double,
    val remaining: Double,
    val triggerPrice: Double,
)

data class AbnormalStockRow(
    val symbol: String,
    val name: String,
    val board: String,
    val price: Double,
    val changePercent: Double,
    val level: String,
    val severe: Boolean,
    val dev3: Double,
    val dev10: Double,
    val dev30: Double,
    val worstKey: String,
    val remaining: Double,
    val triggerPrice: Double,
    val lastTriggerDate: String,
    val signals: List<String> = emptyList(),
    val turnoverRate: Double = 0.0,
    val volumeRatio: Double = 0.0,
    val amount: Double = 0.0,
    val windows: List<AbnormalWindowItem>,
)

data class AbnormalCalcDayRow(
    val date: String,
    val stockChange: Double,
    val indexChange: Double?,
    val dev3: Double?,
    val dev10: Double?,
    val dev30: Double?,
)

data class AbnormalCalcSnapshot(
    val symbol: String,
    val name: String,
    val board: String,
    val price: Double,
    val changePercent: Double,
    val benchmarkLabel: String,
    val level: String,
    val lastTriggerDate: String,
    val thresholdNote: String,
    val error: String,
    val windows: List<AbnormalWindowItem>,
    val rows: List<AbnormalCalcDayRow>,
)

data class RadarSignalRow(
    val symbol: String,
    val name: String,
    val price: Double,
    val changePercent: Double,
    val signalLabel: String,
    val detail: String,
    val triggeredAt: String,
)

// --- Hot Ranks, Futures Consensus, National Team ETFs ---

data class HotStockRankItem(
    val rank: Int,
    val symbol: String,
    val name: String,
    val price: Double,
    val changePercent: Double,
    val source: String,
)

data class FuturesConsensusRow(
    val contract: String,
    val name: String,
    val netPosition: Double,
    val netChange: Double,
    val bias: String,
    val summary: String,
)

data class NationalTeamEtfRow(
    val symbol: String,
    val name: String,
    val netInflow: Double,
    val shareChange: Double,
    val changePercent: Double,
    val tradeDate: String,
)

// --- Portfolio Inspection Full Detail, Optimization & Tomorrow Expectation ---

data class PortfolioHoldingInput(
    val symbol: String,
    val name: String,
    val weightPercent: Int,
    val costPrice: Double? = null,
)

data class PortfolioHoldingAdvice(
    val symbol: String,
    val role: String,
    val priority: String,
    val action: String,
    val conclusion: String,
    val confirmation: String,
    val invalidation: String,
)

data class PortfolioScenarioItem(
    val name: String,
    val condition: String,
    val action: String,
)

data class PortfolioInspectionDetail(
    val id: String,
    val status: String,
    val stage: String,
    val message: String,
    val error: String,
    val completedStocks: Int,
    val totalStocks: Int,
    val traderProfile: String,
    val totalScore: Int?,
    val healthScore: Int,
    val riskResilienceScore: Int,
    val diversificationScore: Int,
    val styleMatchScore: Int,
    val totalPositionPct: Int,
    val cashPct: Int,
    val riskLevel: String,
    val executiveSummary: String,
    val primaryRisks: List<String>,
    val styleBreaches: List<String>,
    val adjustmentOrder: List<String>,
    val holdingAdvice: List<PortfolioHoldingAdvice>,
    val scenarios: List<PortfolioScenarioItem>,
    val updatedAt: String,
)

data class PortfolioOptimizationPlanItem(
    val symbol: String,
    val minWeight: Int,
    val maxWeight: Int,
    val preferredWeight: Int,
    val action: String,
    val reason: String,
)

data class PortfolioOptimizationDetail(
    val id: String,
    val status: String,
    val stage: String,
    val message: String,
    val error: String,
    val summary: String,
    val allocations: List<PortfolioOptimizationPlanItem>,
    val updatedAt: String,
)

data class PortfolioExpectationDetail(
    val id: String,
    val status: String,
    val summaryDate: String,
    val headline: String,
    val overallView: String,
    val actionLines: List<String>,
    val error: String,
)

// --- Review Validation & Trade Journals ---

data class ReviewValidationItem(
    val tradeDate: String,
    val status: String,
    val headline: String,
    val summary: String,
    val hitRate: Double?,
    val highlights: List<String>,
)

data class ReviewJournalItem(
    val id: String,
    val tradeDate: String,
    val title: String,
    val content: String,
    val updatedAt: String,
)

// --- Token Usage & Provider Models ---

data class TokenUsageModuleRow(
    val module: String,
    val model: String,
    val promptTokens: Int,
    val completionTokens: Int,
    val totalTokens: Int,
)

data class TokenUsageSnapshot(
    val totalPrompt: Int,
    val totalCompletion: Int,
    val totalTokens: Int,
    val byModule: List<TokenUsageModuleRow>,
)

/**
 * Typed client for all algorithmic calculation engines and AI workflows
 * already compiled into the embedded Go backend.
 */
class AlgorithmApiClient(
    private val api: BackendApiClient,
) {
    // === 1. Cockpit Patrol & Market Temperature ===

    suspend fun fetchCockpitStatus(): Result<CockpitStatusSnapshot> = api.getJson("/api/v1/cockpit/status").map { root ->
        val d = root["data"]?.obj() ?: root
        CockpitStatusSnapshot(
            autoPatrolEnabled = d.bool("auto_patrol_enabled"),
            intervalMinutes = d.int("interval_minutes").takeIf { it > 0 } ?: 30,
            phase = d.str("phase"),
            running = d.bool("running"),
            aiAvailable = d.bool("ai_available"),
            nextRunLabel = d.str("next_run_label"),
        )
    }

    suspend fun updateCockpitAutoPatrol(enabled: Boolean, intervalMinutes: Int? = null): Result<JsonObject> =
        api.putJson("/api/v1/cockpit/auto-patrol", buildJsonObject {
            put("auto_patrol_enabled", enabled)
            if (intervalMinutes != null) put("interval_minutes", intervalMinutes)
        })

    suspend fun fetchCockpitFacts(): Result<CockpitFactsSnapshot> = api.getJson("/api/v1/cockpit/facts").map { root ->
        val d = root["data"]?.obj() ?: root
        val facts = d["facts"]?.obj() ?: d
        val tempObj = facts["temperature"]?.obj()
        val temp = tempObj?.let { t ->
            MarketTemperatureView(
                value = t.dbl("value"),
                sampleCount = t.int("sample_count"),
                up = t.int("up"),
                down = t.int("down"),
                flat = t.int("flat"),
                upPercent = t.dbl("up_percent"),
                medianChangePercent = t.dbl("median_change_percent"),
                sessionStatus = t.str("session_status"),
                tradeDate = t.str("trade_date"),
                warning = t.str("warning"),
            )
        }
        val emo = facts["emotion"]?.obj()
        val intraday = facts["intraday"]?.obj()
        val scoresObj = (intraday?.takeIf { it.bool("score_available") }?.get("scores")?.obj()) ?: emo?.get("scores")?.obj()
        val scores = scoresObj?.let { s ->
            EmotionScoresView(
                heat = s.dbl("heat"),
                profit = s.dbl("profit"),
                structure = s.dbl("structure"),
                total = s.dbl("total"),
            )
        }
        val limitUpView = facts["limit_up"]?.obj()
        CockpitFactsSnapshot(
            phase = d.str("phase").ifBlank { facts.str("phase") },
            temperature = temp,
            emotionScore = scores?.total ?: emo?.dblOrNull("score"),
            emotionPhase = emo?.str("phase").orEmpty().ifBlank { intraday?.str("status").orEmpty() },
            emotionScores = scores,
            limitUp = limitUpView?.int("limit_up") ?: emo?.int("limit_up") ?: intraday?.int("limit_up") ?: 0,
            limitDown = emo?.int("limit_down") ?: intraday?.int("limit_down") ?: 0,
            broken = limitUpView?.int("reopened_count") ?: emo?.int("broken") ?: intraday?.int("broken") ?: 0,
            maxStreak = limitUpView?.int("max_streak") ?: emo?.int("max_streak") ?: intraday?.int("max_streak") ?: 0,
        )
    }

    suspend fun fetchCockpitBriefs(limit: Int = 5): Result<List<CockpitBriefItem>> =
        api.getJson("/api/v1/cockpit/briefs?limit=$limit").map { root ->
            root.arr("data", "briefs", "items").mapNotNull { el ->
                val b = el.obj() ?: return@mapNotNull null
                CockpitBriefItem(
                    id = b.str("id"),
                    phase = b.str("phase"),
                    sessionDate = b.str("session_date"),
                    label = b.str("label"),
                    status = b.str("status"),
                    narrativeStatus = b.str("narrative_status"),
                    narrative = b.str("narrative"),
                    caveat = b.str("caveat"),
                    unverifiedNumbers = b.strList("unverified_numbers"),
                    error = b.str("error"),
                    startedAt = b.str("started_at"),
                )
            }
        }

    suspend fun triggerCockpitBrief(phase: String = "intraday"): Result<CockpitBriefItem?> =
        api.postJson("/api/v1/cockpit/briefs", buildJsonObject { put("phase", phase) }).map { root ->
            val b = root["data"]?.obj() ?: return@map null
            CockpitBriefItem(
                id = b.str("id"),
                phase = b.str("phase"),
                sessionDate = b.str("session_date"),
                label = b.str("label"),
                status = b.str("status"),
                narrativeStatus = b.str("narrative_status"),
                narrative = b.str("narrative"),
                caveat = b.str("caveat"),
                unverifiedNumbers = b.strList("unverified_numbers"),
                error = b.str("error"),
                startedAt = b.str("started_at"),
            )
        }

    // === 2. Short-Term Emotion Cycle & Ladder Mainline / Theme AI ===

    suspend fun fetchEmotionHistory(): Result<EmotionHistorySnapshot> =
        api.getJson("/api/v1/short-term/emotion-history?delivery=progressive").map { root ->
            val outer = root["data"]?.obj() ?: root
            val data = outer["data"]?.obj() ?: outer
            fun parsePoint(o: JsonObject): EmotionHistoryPoint {
                val raw = o["raw"]?.obj()
                val sc = o["scores"]?.obj()
                return EmotionHistoryPoint(
                    tradeDate = o.str("trade_date"),
                    score = o.dbl("emotion_score", "score"),
                    phase = o.str("phase"),
                    heat = sc?.dbl("heat") ?: 0.0,
                    profit = sc?.dbl("profit") ?: 0.0,
                    structure = sc?.dbl("structure") ?: 0.0,
                    limitUp = raw?.int("limit_up_count") ?: o.int("limit_up"),
                    limitDown = raw?.int("limit_down_count") ?: o.int("limit_down"),
                    broken = raw?.int("broken_count") ?: o.int("broken"),
                    finalBreakRate = raw?.dbl("final_break_rate") ?: 0.0,
                    maxStreak = raw?.int("max_streak") ?: o.int("max_streak"),
                    prevLimitUpReturn = raw?.dbl("previous_limit_up_return") ?: 0.0,
                )
            }
            val pts = data.arr("points").mapNotNull { it.obj()?.let(::parsePoint) }
            val latest = data["latest"]?.obj()?.let(::parsePoint) ?: pts.lastOrNull()
            val intra = data["intraday"]?.obj()
            val intraSc = intra?.get("scores")?.obj()
            EmotionHistorySnapshot(
                points = pts,
                latest = latest,
                intradayStatus = intra?.str("status").orEmpty(),
                intradaySummary = intra?.str("summary").orEmpty(),
                intradayScore = if (intra?.bool("score_available") == true) intraSc?.dbl("total") else null,
                intradaySealRate = intra?.dbl("seal_rate") ?: 0.0,
            )
        }

    suspend fun fetchLadderMainlineAI(): Result<LadderMainlineAIView?> =
        api.getJson("/api/v1/short-term/ladder-mainline-ai").map { root ->
            parseMainlineEntry(root["data"]?.obj() ?: root)
        }

    suspend fun triggerLadderMainlineAI(tradeDate: String = "", force: Boolean = true, allowWeb: Boolean = false): Result<LadderMainlineAIView?> =
        api.postJson("/api/v1/short-term/ladder-mainline-ai", buildJsonObject {
            if (tradeDate.isNotBlank()) put("trade_date", tradeDate)
            put("force", force)
            put("allow_web", allowWeb)
        }).map { root ->
            parseMainlineEntry(root["data"]?.obj() ?: root)
        }

    private fun parseMainlineEntry(obj: JsonObject?): LadderMainlineAIView? {
        if (obj == null) return null
        val entry = obj["entry"]?.obj() ?: obj
        val res = entry["result"]?.obj()
        val mainlines = res?.arr("mainlines")?.mapNotNull { el ->
            val m = el.obj() ?: return@mapNotNull null
            val rolesObj = m["roles"]?.obj()
            val roles = buildList {
                rolesObj?.get("space_leader")?.obj()?.let { add(MainlineRoleRef("空间龙", it.str("symbol"), it.str("name"), it.str("note"))) }
                rolesObj?.get("capacity_core")?.obj()?.let { add(MainlineRoleRef("容量核心", it.str("symbol"), it.str("name"), it.str("note"))) }
                rolesObj?.get("elastic_pioneer")?.obj()?.let { add(MainlineRoleRef("弹性先锋", it.str("symbol"), it.str("name"), it.str("note"))) }
                rolesObj?.get("risk_canary")?.obj()?.let { add(MainlineRoleRef("风险风向标", it.str("symbol"), it.str("name"), it.str("note"))) }
                rolesObj?.arr("catch_up")?.forEach { cu ->
                    cu.obj()?.let { add(MainlineRoleRef("补涨", it.str("symbol"), it.str("name"), it.str("note"))) }
                }
            }
            MainlineThemeAI(
                name = m.str("name"),
                tier = m.str("tier"),
                lifecycle = m.str("lifecycle"),
                catalystGrade = m.str("catalyst_grade"),
                catalystSummary = m.str("catalyst_summary"),
                thesis = m.str("thesis"),
                roles = roles,
                strengthenSignals = m.strList("strengthen_signals"),
                invalidationSignals = m.strList("invalidation_signals"),
            )
        } ?: emptyList()

        return LadderMainlineAIView(
            tradeDate = entry.str("trade_date"),
            status = entry.str("status").ifBlank { if (res != null) "success" else "idle" },
            regimeLabel = res?.str("regime_label", "regime").orEmpty(),
            headline = res?.str("headline").orEmpty(),
            confidence = res?.str("confidence").orEmpty(),
            rotationWatch = res?.str("rotation_watch").orEmpty(),
            caveat = res?.str("caveat").orEmpty(),
            error = entry.str("error"),
            mainlines = mainlines,
        )
    }

    suspend fun triggerLadderThemeAI(symbol: String, name: String, existingTheme: String = "", force: Boolean = true): Result<LadderThemeAIResultView> =
        api.postJson("/api/v1/short-term/ladder-theme-ai", buildJsonObject {
            put("symbol", symbol)
            put("name", name)
            if (existingTheme.isNotBlank()) put("existing_theme", existingTheme)
            put("force", force)
        }).map { root ->
            val e = root["data"]?.obj() ?: root
            val res = e["result"]?.obj()
            LadderThemeAIResultView(
                symbol = e.str("symbol").ifBlank { symbol },
                status = e.str("status"),
                themes = res?.strList("themes") ?: emptyList(),
                reason = res?.str("reason").orEmpty(),
                confidence = res?.str("confidence").orEmpty(),
                error = e.str("error"),
            )
        }

    // === 3. Intraday & Daily Resonance Scanner ===

    suspend fun scanResonance(
        symbol: String,
        daily: Boolean = true,
        scope: String = "market",
        orthogonal: Boolean = true,
        limit: Int = 12,
    ): Result<ResonanceScanSnapshot> {
        val enc = URLEncoder.encode(symbol.trim(), "UTF-8")
        val path = if (daily) {
            "/api/v1/market/resonance/daily/scan?symbol=$enc&scope=$scope&limit=$limit&orthogonal=${if (orthogonal) 1 else 0}"
        } else {
            "/api/v1/market/resonance/scan?symbol=$enc&scope=$scope&limit=$limit&orthogonal=${if (orthogonal) 1 else 0}"
        }
        return api.getJson(path).map { root ->
            val d = root["data"]?.obj() ?: root
            val target = d["target"]?.obj()
            fun parseCand(o: JsonObject): ResonanceCandidateItem {
                val dim = o["dimensions"]?.obj()
                return ResonanceCandidateItem(
                    symbol = o.str("symbol"),
                    name = o.str("name").ifBlank { o.str("symbol") },
                    instrumentType = o.str("instrument_type"),
                    industry = o.str("industry"),
                    latestPrice = o.dbl("latest_price", "end_close", "close"),
                    changePercent = o.dbl("change_percent", "latest_change_percent", "period_return"),
                    sessionScore = o.int("session_score", "period_score", "recent_score", "score"),
                    signedCorr = o.dbl("signed_corr", "corr"),
                    excessCorr = o.dbl("excess_price_corr", "excess_corr"),
                    role = o.str("role"),
                    roleKey = o.str("role_key"),
                    lagMinutes = o.int("lag_minutes", "lag_days"),
                    asymmetryLabel = o.str("asymmetry_label"),
                    volumeStatus = o.str("volume_status"),
                    priceSync = dim?.int("price_sync") ?: 0,
                    elasticityScore = dim?.int("elasticity_asymmetry") ?: 0,
                    leadLagScore = dim?.int("lead_lag_score") ?: 0,
                    volumeSync = dim?.int("volume_ratio_sync") ?: 0,
                    sharedThemes = o.strList("shared_themes"),
                )
            }
            ResonanceScanSnapshot(
                targetSymbol = target?.str("symbol").orEmpty().ifBlank { symbol },
                targetName = target?.str("name").orEmpty().ifBlank { symbol },
                targetChangePct = target?.dbl("change_percent", "latest_change_percent", "period_return") ?: 0.0,
                scope = d.str("scope").ifBlank { scope },
                scanMode = d.str("scan_mode").ifBlank { if (daily) "daily" else "intraday" },
                universeCount = d.int("universe_count"),
                computeMs = d.int("compute_ms", "total_ms").toLong(),
                note = d.str("note"),
                items = d.arr("items").mapNotNull { it.obj()?.let(::parseCand) },
                seesawItems = d.arr("seesaw_items").mapNotNull { it.obj()?.let(::parseCand) },
            )
        }
    }

    // === 5. Abnormal Deviation Engine, Calculator & Radar ===

    suspend fun fetchMonitorAbnormal(tab: String = "all", limit: Int = 40): Result<List<AbnormalStockRow>> =
        api.getJson("/api/v1/monitor/abnormal?tab=$tab&limit=$limit").map { root ->
            val d = root["data"]?.obj() ?: root
            d.arr("items").mapNotNull { el ->
                val o = el.obj() ?: return@mapNotNull null
                AbnormalStockRow(
                    symbol = o.str("symbol"),
                    name = o.str("name").ifBlank { o.str("symbol") },
                    board = o.str("board"),
                    price = o.dbl("price"),
                    changePercent = o.dbl("change_percent"),
                    level = o.str("level"),
                    severe = o.bool("severe"),
                    dev3 = o.dbl("dev_3d"),
                    dev10 = o.dbl("dev_10d"),
                    dev30 = o.dbl("dev_30d"),
                    worstKey = o.str("worst_key"),
                    remaining = o.dbl("remaining"),
                    triggerPrice = o.dbl("trigger_price"),
                    lastTriggerDate = o.str("last_trigger_date"),
                    signals = o.strList("signals"),
                    turnoverRate = o.dbl("turnover_rate"),
                    volumeRatio = o.dbl("volume_ratio"),
                    amount = o.dbl("amount"),
                    windows = o.arr("windows").mapNotNull { it.obj()?.let(::parseAbnormalWindow) },
                )
            }
        }

    suspend fun calcMonitorAbnormal(symbol: String): Result<AbnormalCalcSnapshot> {
        val enc = URLEncoder.encode(symbol.trim(), "UTF-8")
        return api.getJson("/api/v1/monitor/abnormal/calc?symbol=$enc").map { root ->
            val d = root["data"]?.obj() ?: root
            AbnormalCalcSnapshot(
                symbol = d.str("symbol").ifBlank { symbol },
                name = d.str("name").ifBlank { symbol },
                board = d.str("board"),
                price = d.dbl("price"),
                changePercent = d.dbl("change_percent"),
                benchmarkLabel = d.str("benchmark_label"),
                level = d.str("level"),
                lastTriggerDate = d.str("last_trigger_date"),
                thresholdNote = d.str("threshold_note"),
                error = d.str("error"),
                windows = d.arr("windows").mapNotNull { it.obj()?.let(::parseAbnormalWindow) },
                rows = d.arr("rows").mapNotNull { el ->
                    val r = el.obj() ?: return@mapNotNull null
                    AbnormalCalcDayRow(
                        date = r.str("date"),
                        stockChange = r.dbl("stock_change"),
                        indexChange = r.dblOrNull("index_change"),
                        dev3 = r.dblOrNull("dev_3d"),
                        dev10 = r.dblOrNull("dev_10d"),
                        dev30 = r.dblOrNull("dev_30d"),
                    )
                }.takeLast(12).reversed(),
            )
        }
    }

    private fun parseAbnormalWindow(w: JsonObject): AbnormalWindowItem = AbnormalWindowItem(
        key = w.str("key"),
        label = w.str("label"),
        dev = w.dbl("dev"),
        threshold = w.dbl("threshold"),
        direction = w.str("direction"),
        progress = w.dbl("progress"),
        remaining = w.dbl("remaining"),
        triggerPrice = w.dbl("trigger_price"),
    )

    suspend fun fetchMonitorRadar(force: Boolean = false): Result<List<RadarSignalRow>> =
        api.getJson("/api/v1/monitor/radar?force=${if (force) 1 else 0}").map { root ->
            val d = root["data"]?.obj() ?: root
            d.arr("items", "signals", "events").mapNotNull { el ->
                val o = el.obj() ?: return@mapNotNull null
                RadarSignalRow(
                    symbol = o.str("symbol"),
                    name = o.str("name").ifBlank { o.str("symbol") },
                    price = o.dbl("price", "last"),
                    changePercent = o.dbl("change_percent"),
                    signalLabel = o.str("signal_label", "kind", "signal", "tag"),
                    detail = o.str("detail", "reason", "summary"),
                    triggeredAt = o.str("triggered_at", "time", "updated_at"),
                )
            }.filter { it.symbol.isNotBlank() }
        }

    // === 6. Hot Ranks, Futures Consensus & National Team ETFs ===

    suspend fun fetchHotStockRanks(): Result<List<HotStockRankItem>> =
        api.getJson("/api/v1/stocks/hot-ranks").map { root ->
            val data = root["data"]
            val list = when (data) {
                is JsonArray -> data
                is JsonObject -> data.arr("items", "eastmoney", "ranks", "stocks")
                else -> root.arr("items")
            }
            list.mapIndexedNotNull { idx, el ->
                val o = el.obj() ?: return@mapIndexedNotNull null
                HotStockRankItem(
                    rank = o.int("rank").takeIf { it > 0 } ?: (idx + 1),
                    symbol = o.str("symbol", "code"),
                    name = o.str("name"),
                    price = o.dbl("price", "last"),
                    changePercent = o.dbl("change_percent"),
                    source = o.str("source", "platform"),
                )
            }.filter { it.symbol.isNotBlank() }
        }

    suspend fun fetchFuturesConsensus(): Result<List<FuturesConsensusRow>> =
        api.getJson("/api/v1/market/futures-consensus").map { root ->
            val d = root["data"]?.obj() ?: root
            d.arr("items", "contracts", "consensus", "data").mapNotNull { el ->
                val o = el.obj() ?: return@mapNotNull null
                FuturesConsensusRow(
                    contract = o.str("contract", "symbol", "product"),
                    name = o.str("name", "label", "product_name").ifBlank { o.str("contract", "product") },
                    netPosition = o.dbl("net_position", "net_long", "citic_net"),
                    netChange = o.dbl("net_change", "net_long_change", "daily_net_change"),
                    bias = o.str("bias", "signal", "stance"),
                    summary = o.str("summary", "note", "interpretation"),
                )
            }.filter { it.name.isNotBlank() }
        }

    suspend fun fetchNationalTeamEtfs(): Result<List<NationalTeamEtfRow>> =
        api.getJson("/api/v1/market/national-team-etfs/subscriptions").map { root ->
            val d = root["data"]?.obj() ?: root
            d.arr("items", "etfs", "data").mapNotNull { el ->
                val o = el.obj() ?: return@mapNotNull null
                NationalTeamEtfRow(
                    symbol = o.str("symbol", "code"),
                    name = o.str("name"),
                    netInflow = o.dbl("net_inflow", "estimated_net_inflow", "net_amount"),
                    shareChange = o.dbl("share_change", "unit_change"),
                    changePercent = o.dbl("change_percent"),
                    tradeDate = o.str("trade_date", "date"),
                )
            }.filter { it.name.isNotBlank() }
        }

    // === 7. Stock Research Actions (Verify / Resume / Cancel / Delete) ===

    suspend fun verifyStockResearch(id: String): Result<String> =
        api.postJson("/api/v1/instruments/research/${URLEncoder.encode(id, "UTF-8")}/verify").map { root ->
            val d = root["data"]?.obj() ?: root
            val v = d["verification"]?.obj() ?: d
            v.str("summary").ifBlank { "已完成研究条件核验" }
        }

    suspend fun resumeStockResearch(id: String): Result<JsonObject> =
        api.postJson("/api/v1/instruments/research/${URLEncoder.encode(id, "UTF-8")}/resume")

    suspend fun cancelStockResearch(id: String): Result<JsonObject> =
        api.postJson("/api/v1/instruments/research/${URLEncoder.encode(id, "UTF-8")}/cancel")

    suspend fun deleteStockResearch(id: String): Result<Unit> =
        api.delete("/api/v1/instruments/research/${URLEncoder.encode(id, "UTF-8")}")

    // === 8. Portfolio Inspection Create, Full Detail, AI Optimization & Tomorrow Expectation ===

    suspend fun createPortfolioInspection(
        traderProfile: String,
        holdings: List<PortfolioHoldingInput>,
        researchLevel: String = "quick",
        horizon: String = "swing",
    ): Result<PortfolioInspectionDetail> =
        api.postJson("/api/v1/portfolio-inspections", buildJsonObject {
            put("trader_profile", traderProfile)
            put("horizon", horizon)
            put("research_level", researchLevel)
            put("holdings", buildJsonArray {
                holdings.forEach { h ->
                    add(buildJsonObject {
                        put("symbol", h.symbol)
                        if (h.name.isNotBlank()) put("name", h.name)
                        put("weight_percent", h.weightPercent)
                        if (h.costPrice != null && h.costPrice > 0) put("cost_price", h.costPrice)
                    })
                }
            })
        }).map { root ->
            parsePortfolioDetail(root["data"]?.obj() ?: root)
        }

    suspend fun fetchPortfolioInspectionDetail(id: String): Result<PortfolioInspectionDetail> =
        api.getJson("/api/v1/portfolio-inspections/${URLEncoder.encode(id, "UTF-8")}").map { root ->
            parsePortfolioDetail(root["data"]?.obj() ?: root)
        }

    private fun parsePortfolioDetail(job: JsonObject): PortfolioInspectionDetail {
        val req = job["request"]?.obj()
        val report = job["report"]?.obj()
        val metrics = report?.get("metrics")?.obj()
        val conc = report?.get("conclusion")?.obj()
        val advice = conc?.arr("holdings")?.mapNotNull { el ->
            val o = el.obj() ?: return@mapNotNull null
            PortfolioHoldingAdvice(
                symbol = o.str("symbol"),
                role = o.str("portfolio_role"),
                priority = o.str("action_priority"),
                action = o.str("action"),
                conclusion = o.str("conclusion"),
                confirmation = o.str("confirmation"),
                invalidation = o.str("invalidation"),
            )
        } ?: emptyList()
        val scenarios = conc?.arr("scenarios")?.mapNotNull { el ->
            val o = el.obj() ?: return@mapNotNull null
            PortfolioScenarioItem(
                name = o.str("name"),
                condition = o.str("condition"),
                action = o.str("portfolio_action"),
            )
        } ?: emptyList()
        return PortfolioInspectionDetail(
            id = job.str("id"),
            status = job.str("status"),
            stage = job.str("stage"),
            message = job.str("message"),
            error = job.str("error"),
            completedStocks = job.int("completed_stocks"),
            totalStocks = job.int("total_stocks"),
            traderProfile = req?.str("trader_profile").orEmpty(),
            totalScore = conc?.intOrNull("total_score") ?: metrics?.intOrNull("health_score"),
            healthScore = metrics?.int("health_score") ?: 0,
            riskResilienceScore = metrics?.int("risk_resilience_score") ?: 0,
            diversificationScore = metrics?.int("diversification_score") ?: 0,
            styleMatchScore = metrics?.int("style_match_score") ?: 0,
            totalPositionPct = metrics?.int("total_position_percent") ?: 0,
            cashPct = metrics?.int("cash_percent") ?: 0,
            riskLevel = conc?.str("risk_level").orEmpty(),
            executiveSummary = conc?.str("executive_summary").orEmpty().ifBlank { job.str("message") },
            primaryRisks = conc?.strList("primary_risks") ?: emptyList(),
            styleBreaches = metrics?.strList("style_breaches") ?: emptyList(),
            adjustmentOrder = conc?.strList("adjustment_order") ?: emptyList(),
            holdingAdvice = advice,
            scenarios = scenarios,
            updatedAt = job.str("updated_at", "completed_at"),
        )
    }

    suspend fun triggerPortfolioOptimization(inspectionId: String): Result<PortfolioOptimizationDetail> =
        api.postJson(
            "/api/v1/portfolio-inspections/${URLEncoder.encode(inspectionId, "UTF-8")}/optimizations",
            buildJsonObject {},
        ).map { root -> parseOptimization(root["data"]?.obj() ?: root) }

    suspend fun fetchPortfolioOptimizations(inspectionId: String): Result<List<PortfolioOptimizationDetail>> =
        api.getJson("/api/v1/portfolio-inspections/${URLEncoder.encode(inspectionId, "UTF-8")}/optimizations").map { root ->
            root.arr("data").mapNotNull { it.obj()?.let(::parseOptimization) }
        }

    suspend fun fetchPortfolioOptimizationDetail(optId: String): Result<PortfolioOptimizationDetail> =
        api.getJson("/api/v1/portfolio-optimizations/${URLEncoder.encode(optId, "UTF-8")}").map { root ->
            parseOptimization(root["data"]?.obj() ?: root)
        }

    private fun parseOptimization(obj: JsonObject): PortfolioOptimizationDetail {
        val result = obj["result"]?.obj() ?: obj["report"]?.obj()
        val plans = result?.arr("plans")
        val firstPlan = plans?.firstOrNull()?.obj()
        val allocs = (firstPlan?.arr("allocations") ?: result?.arr("allocations") ?: emptyList()).mapNotNull { el ->
            val a = el.obj() ?: return@mapNotNull null
            val inv = a["investment"]?.obj()
            PortfolioOptimizationPlanItem(
                symbol = a.str("symbol"),
                minWeight = a.int("min_weight"),
                maxWeight = a.int("max_weight"),
                preferredWeight = a.int("preferred_weight"),
                action = inv?.str("action").orEmpty(),
                reason = a.str("reason").ifBlank { inv?.str("portfolio_fit").orEmpty() },
            )
        }
        return PortfolioOptimizationDetail(
            id = obj.str("id"),
            status = obj.str("status"),
            stage = obj.str("stage"),
            message = obj.str("message"),
            error = obj.str("error"),
            summary = firstPlan?.str("summary", "rationale").orEmpty()
                .ifBlank { result?.str("executive_summary", "summary").orEmpty() }
                .ifBlank { obj.str("message") },
            allocations = allocs,
            updatedAt = obj.str("updated_at", "completed_at"),
        )
    }

    suspend fun triggerPortfolioExpectation(summaryDate: String, inspectionId: String = ""): Result<PortfolioExpectationDetail> =
        api.postJson("/api/v1/reviews/portfolio-expectations", buildJsonObject {
            put("summary_date", summaryDate)
            if (inspectionId.isNotBlank()) put("inspection_id", inspectionId)
        }).map { root -> parseExpectation(root["data"]?.obj() ?: root) }

    suspend fun fetchLatestPortfolioExpectation(summaryDate: String): Result<PortfolioExpectationDetail?> {
        val enc = URLEncoder.encode(summaryDate, "UTF-8")
        return api.getJson("/api/v1/reviews/portfolio-expectations/latest?summary_date=$enc").map { root ->
            val d = root["data"]?.obj() ?: return@map null
            parseExpectation(d)
        }
    }

    private fun parseExpectation(obj: JsonObject): PortfolioExpectationDetail {
        val rep = obj["report"]?.obj()
        val lines = rep?.arr("holdings")?.mapNotNull { el ->
            val h = el.obj() ?: return@mapNotNull null
            val sym = h.str("name", "symbol")
            val act = h.str("plan", "action", "expectation", "summary")
            if (sym.isNotBlank() && act.isNotBlank()) "$sym：$act" else act
        }?.filter { it.isNotBlank() } ?: emptyList()
        return PortfolioExpectationDetail(
            id = obj.str("id"),
            status = obj.str("status"),
            summaryDate = obj.str("summary_date"),
            headline = rep?.str("headline", "market_bias").orEmpty().ifBlank { obj.str("message") },
            overallView = rep?.str("executive_summary", "summary").orEmpty(),
            actionLines = lines,
            error = obj.str("error"),
        )
    }

    // === 9. Review AI Analyze, Daily Validation & Trade Journals ===

    suspend fun analyzeReviewPost(postId: String): Result<JsonObject> =
        api.postJson("/api/v1/reviews/posts/${URLEncoder.encode(postId, "UTF-8")}/analyze")

    suspend fun fetchDailyValidation(): Result<ReviewValidationItem?> =
        api.getJson("/api/v1/reviews/daily-validation").map { root ->
            val d = root["data"]?.obj() ?: return@map null
            val v = d["validation"]?.obj() ?: d
            val summary = v.str("summary", "executive_summary", "overall_assessment")
            if (summary.isBlank() && v.str("trade_date").isBlank()) return@map null
            ReviewValidationItem(
                tradeDate = v.str("trade_date", "validation_date"),
                status = v.str("status").ifBlank { "ready" },
                headline = v.str("headline"),
                summary = summary,
                hitRate = v.dblOrNull("hit_rate", "accuracy_rate"),
                highlights = v.strList("highlights", "lessons", "key_findings"),
            )
        }

    suspend fun triggerDailyValidation(): Result<JsonObject> = api.postJson("/api/v1/reviews/daily-validation")

    suspend fun fetchReviewJournals(): Result<List<ReviewJournalItem>> =
        api.getJson("/api/v1/reviews/journals").map { root ->
            root.arr("data", "journals", "items").mapNotNull { el ->
                val o = el.obj() ?: return@mapNotNull null
                ReviewJournalItem(
                    id = o.str("id"),
                    tradeDate = o.str("trade_date", "date"),
                    title = o.str("title"),
                    content = o.str("content", "body", "notes"),
                    updatedAt = o.str("updated_at", "created_at"),
                )
            }
        }

    suspend fun saveReviewJournal(tradeDate: String, title: String, content: String): Result<JsonObject> =
        api.postJson("/api/v1/reviews/journals", buildJsonObject {
            put("trade_date", tradeDate)
            put("title", title.trim())
            put("content", content.trim())
        })

    // === 10. Provider Model Discovery & AI Token Usage Audit ===

    suspend fun fetchProviderModels(
        provider: String,
        baseUrl: String,
        apiMode: String,
        apiKey: String?,
    ): Result<List<String>> = api.postJson("/api/v1/settings/llm/models", buildJsonObject {
        put("provider", provider)
        put("base_url", baseUrl.trim())
        put("api_mode", apiMode)
        if (!apiKey.isNullOrBlank()) put("api_key", apiKey.trim())
    }).map { root ->
        val d = root["data"]?.obj() ?: root
        d.arr("models").mapNotNull { el -> el.obj()?.str("id")?.takeIf { it.isNotBlank() } }.distinct().take(40)
    }

    suspend fun fetchTokenUsageSummary(): Result<TokenUsageSnapshot> =
        api.getJson("/api/v1/settings/token-usage").map { root ->
            val d = root["data"]?.obj() ?: root
            val total = d["total"]?.obj()
            val byMod = linkedMapOf<String, TokenUsageModuleRow>()
            d.arr("rows").forEach { el ->
                val r = el.obj() ?: return@forEach
                val mod = r.str("module").ifBlank { "other" }
                val mdl = r.str("model")
                val key = "$mod|$mdl"
                val prev = byMod[key]
                byMod[key] = TokenUsageModuleRow(
                    module = mod,
                    model = mdl,
                    promptTokens = (prev?.promptTokens ?: 0) + r.int("prompt_tokens"),
                    completionTokens = (prev?.completionTokens ?: 0) + r.int("completion_tokens"),
                    totalTokens = (prev?.totalTokens ?: 0) + r.int("total_tokens"),
                )
            }
            TokenUsageSnapshot(
                totalPrompt = total?.int("prompt_tokens") ?: 0,
                totalCompletion = total?.int("completion_tokens") ?: 0,
                totalTokens = total?.int("total_tokens") ?: 0,
                byModule = byMod.values.sortedByDescending { it.totalTokens },
            )
        }
}

private fun JsonElement.obj(): JsonObject? = this as? JsonObject

private fun JsonObject.arr(vararg keys: String): List<JsonElement> {
    for (k in keys) {
        val el = this[k]
        if (el is JsonArray) return el
    }
    return emptyList()
}

private fun JsonObject.str(vararg keys: String): String {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.contentOrNull?.trim()
        if (!v.isNullOrEmpty()) return v
    }
    return ""
}

private fun JsonObject.dbl(vararg keys: String): Double = dblOrNull(*keys) ?: 0.0

private fun JsonObject.dblOrNull(vararg keys: String): Double? {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.doubleOrNull
        if (v != null) return v
    }
    return null
}

private fun JsonObject.int(vararg keys: String): Int = intOrNull(*keys) ?: 0

private fun JsonObject.intOrNull(vararg keys: String): Int? {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.intOrNull
        if (v != null) return v
    }
    return null
}

private fun JsonObject.bool(vararg keys: String): Boolean {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.booleanOrNull
        if (v != null) return v
    }
    return false
}

private fun JsonObject.strList(vararg keys: String): List<String> {
    for (k in keys) {
        val a = this[k] as? JsonArray ?: continue
        return a.mapNotNull { el ->
            el.jsonPrimitive.contentOrNull?.trim()?.takeIf { it.isNotEmpty() }
        }
    }
    return emptyList()
}
