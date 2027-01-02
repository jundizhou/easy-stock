package org.easystock.core.backend

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

data class MarketIndexQuote(
    val symbol: String,
    val name: String,
    val price: Double,
    val change: Double = 0.0,
    val changePercent: Double,
    val amount: Double = 0.0,
)

data class MarketNewsItem(
    val id: String,
    val title: String,
    val content: String,
    val publishedAt: String,
    val tags: List<String>,
)

data class WatchlistRow(
    val symbol: String,
    val name: String,
    val price: Double,
    val changePercent: Double,
    val alertCount: Int = 0,
    val note: String = "",
)

data class LimitUpTierStock(
    val symbol: String,
    val name: String,
    val price: Double,
    val streak: Int,
    val streakLabel: String,
    val theme: String,
    val changePercent: Double,
    val limitTime: String,
    val amount: Double,
)

data class LimitUpLadderOverview(
    val tradeDate: String,
    val limitUpCount: Int,
    val boardCount: Int,
    val firstBoardCount: Int,
    val maxStreak: Int,
    val reopenedCount: Int,
    val stocks: List<LimitUpTierStock>,
    val hotConcepts: List<String>,
)

data class ThemeSummaryRow(
    val id: String,
    val name: String,
    val changePercent: Double,
    val risingNodes: Int,
    val matchedNodes: Int,
    val leaders: List<String>,
)

data class SectorFlowRow(
    val code: String,
    val name: String,
    val changePercent: Double,
    val mainNetInflow: Double,
    val mainNetRatio: Double,
    val fiveDayMainNet: Double,
)

data class BillboardRow(
    val tradeDate: String,
    val symbol: String,
    val name: String,
    val closePrice: Double,
    val changePercent: Double,
    val netAmount: Double,
    val reason: String,
    val institutionBuyers: Int,
)

data class StockSuggestionItem(
    val symbol: String,
    val name: String,
    val market: String,
)

data class KLineBar(
    val time: String,
    val open: Double,
    val high: Double,
    val low: Double,
    val close: Double,
    val volume: Double,
)

data class StockQuoteDetail(
    val symbol: String,
    val name: String,
    val price: Double,
    val change: Double,
    val changePercent: Double,
    val open: Double,
    val high: Double,
    val low: Double,
    val prevClose: Double,
    val volume: Double,
    val amount: Double,
    val turnoverRate: Double,
)

data class StockResearchItem(
    val id: String,
    val symbol: String,
    val name: String,
    val status: String,
    val stage: String,
    val level: String,
    val purpose: String,
    val horizon: String,
    val runtime: String,
    val model: String,
    val score: Int? = null,
    val profileTags: List<String> = emptyList(),
    val trendStrength: String = "",
    val trendPhase: String = "",
    val supportPrice: Double = 0.0,
    val resistancePrice: Double = 0.0,
    val return20d: Double = 0.0,
    val headline: String,
    val decisionAction: String,
    val thesis: String,
    val supportPoints: List<String>,
    val counterPoints: List<String>,
    val redFlags: List<String>,
    val tradingMainlines: List<String> = emptyList(),
    val catalysts: List<String> = emptyList(),
    val valuationSummary: String = "",
    val entryPlan: String = "",
    val stopPlan: String = "",
    val targetPlan: String = "",
    val scenarios: List<String> = emptyList(),
    val resumeAvailable: Boolean = false,
    val updatedAt: String,
    val error: String,
)

data class PortfolioInspectionItem(
    val id: String,
    val status: String,
    val stage: String,
    val completedStocks: Int,
    val totalStocks: Int,
    val totalScore: Double?,
    val summary: String,
    val updatedAt: String,
    val holdings: List<String>,
)

data class ReviewPostItem(
    val id: String,
    val source: String,
    val authorName: String,
    val title: String,
    val contentText: String,
    val originalUrl: String,
    val publishedAt: String,
    val aiSummary: String,
    val aiKeyPoints: List<String>,
)

data class DailySummaryView(
    val tradeDate: String,
    val articleCount: Int,
    val authorCount: Int,
    val executiveSummary: String,
    val marketRegime: String,
    val marketAnalysis: String,
    val consensus: List<String>,
    val disagreements: List<String>,
    val scenarios: List<String>,
)

data class MasteryTraderItem(
    val id: String,
    val name: String,
    val documentCount: Int,
    val readingMinutes: Int,
    val tags: List<String>,
    val quote: String,
)

data class MasteryDocumentItem(
    val id: String,
    val title: String,
    val content: String,
)

data class LLMSettingsSnapshot(
    val runtime: String,
    val provider: String,
    val baseUrl: String,
    val model: String,
    val apiMode: String,
    val apiKeyConfigured: Boolean,
    val apiKeyMasked: String,
    val agentConfigured: Boolean,
    val agentAvailable: Boolean,
    val agentMessage: String,
    val configurationId: String,
    val activeProfileId: String,
)

data class AgentSkillItem(
    val name: String,
    val description: String,
    val category: String,
    val enabled: Boolean,
)

data class AgentMcpItem(
    val name: String,
    val transport: String,
    val url: String,
    val enabled: Boolean,
)

data class AgentExtensionSnapshot(
    val reasoningEffort: String,
    val reasoningOptions: List<Pair<String, String>>,
    val skills: List<AgentSkillItem>,
    val mcpServers: List<AgentMcpItem>,
)

/**
 * Full-featured typed HTTP client driving the 100% native Android Jetpack Compose UI
 * directly against the embedded Go + CloudWeGo Eino backend (or desktop companion).
 */
class BackendApiClient(
    private val endpointProvider: () -> BackendEndpoint?,
) {
    private val json = Json { ignoreUnknownKeys = true }
    private val client = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(30, TimeUnit.SECONDS)
        .build()

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    suspend fun getJson(path: String): Result<JsonObject> = withContext(Dispatchers.IO) {
        val ep = endpointProvider() ?: return@withContext Result.failure(IllegalStateException("后端尚未就绪"))
        runCatching {
            val req = Request.Builder()
                .url("${ep.backendUrl.trimEnd('/')}$path")
                .header("X-A-Stock-Token", ep.token)
                .get()
                .build()
            client.newCall(req).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) error(extractErrorMessage(resp.code, body))
                json.parseToJsonElement(body).jsonObject
            }
        }
    }

    suspend fun postJson(path: String, payload: JsonObject = buildJsonObject {}): Result<JsonObject> =
        sendBody("POST", path, payload)

    suspend fun putJson(path: String, payload: JsonObject): Result<JsonObject> =
        sendBody("PUT", path, payload)

    private suspend fun sendBody(method: String, path: String, payload: JsonObject): Result<JsonObject> =
        withContext(Dispatchers.IO) {
            val ep = endpointProvider() ?: return@withContext Result.failure(IllegalStateException("后端尚未就绪"))
            runCatching {
                val req = Request.Builder()
                    .url("${ep.backendUrl.trimEnd('/')}$path")
                    .header("X-A-Stock-Token", ep.token)
                    .method(method, payload.toString().toRequestBody(jsonMediaType))
                    .build()
                client.newCall(req).execute().use { resp ->
                    val body = resp.body?.string().orEmpty()
                    if (!resp.isSuccessful) error(extractErrorMessage(resp.code, body))
                    if (body.isBlank()) buildJsonObject {} else json.parseToJsonElement(body).jsonObject
                }
            }
        }

    suspend fun delete(path: String): Result<Unit> = withContext(Dispatchers.IO) {
        val ep = endpointProvider() ?: return@withContext Result.failure(IllegalStateException("后端尚未就绪"))
        runCatching {
            val req = Request.Builder()
                .url("${ep.backendUrl.trimEnd('/')}$path")
                .header("X-A-Stock-Token", ep.token)
                .delete()
                .build()
            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error(extractErrorMessage(resp.code, resp.body?.string().orEmpty()))
            }
        }
    }

    private fun extractErrorMessage(code: Int, body: String): String {
        val parsed = runCatching { json.parseToJsonElement(body).jsonObject }.getOrNull()
        val errMsg = parsed?.str("error", "message").orEmpty()
        return if (errMsg.isNotBlank()) errMsg else "HTTP $code: ${body.take(160)}"
    }

    // --- Market & Home ---

    suspend fun fetchMarketIndexes(): Result<List<MarketIndexQuote>> = getJson("/api/v1/market/indexes").map { root ->
        root.extractArray("data", "indexes", "items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            MarketIndexQuote(
                symbol = obj.str("symbol", "code"),
                name = obj.str("name"),
                price = obj.dbl("price", "close", "last"),
                change = obj.dbl("change"),
                changePercent = obj.dbl("change_percent", "pct_change"),
                amount = obj.dbl("amount", "turnover"),
            )
        }.filter { it.name.isNotBlank() }
    }

    suspend fun fetchMarketNews(limit: Int = 20): Result<List<MarketNewsItem>> =
        getJson("/api/v1/market/news?limit=$limit").map { root ->
            root.extractArray("data", "items").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                MarketNewsItem(
                    id = obj.str("id").ifBlank { obj.str("title").hashCode().toString() },
                    title = obj.str("title"),
                    content = obj.str("content"),
                    publishedAt = obj.str("published_at"),
                    tags = obj["tags"]?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull } ?: emptyList(),
                )
            }.filter { it.title.isNotBlank() || it.content.isNotBlank() }
        }

    suspend fun fetchRealtimeQuote(symbol: String): Result<StockQuoteDetail?> {
        val enc = URLEncoder.encode(symbol, "UTF-8")
        return getJson("/api/v1/quotes/realtime?symbols=$enc").map { root ->
            val obj = root.extractArray("data").firstOrNull()?.asObjectOrNull() ?: return@map null
            StockQuoteDetail(
                symbol = obj.str("symbol").ifBlank { symbol },
                name = obj.str("name"),
                price = obj.dbl("price", "last"),
                change = obj.dbl("change"),
                changePercent = obj.dbl("change_percent"),
                open = obj.dbl("open"),
                high = obj.dbl("high"),
                low = obj.dbl("low"),
                prevClose = obj.dbl("prev_close", "pre_close"),
                volume = obj.dbl("volume"),
                amount = obj.dbl("amount"),
                turnoverRate = obj.dbl("turnover_rate"),
            )
        }
    }

    suspend fun fetchMonitorWatchlist(): Result<List<WatchlistRow>> = getJson("/api/v1/monitor/watchlist").map { root ->
        root.extractArray("data", "watchlist", "items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            val quote = obj["quote"]?.asObjectOrNull()
            WatchlistRow(
                symbol = obj.str("symbol"),
                name = obj.str("name").ifBlank { quote?.str("name").orEmpty() },
                price = quote?.dbl("price", "last") ?: obj.dbl("price", "last"),
                changePercent = quote?.dbl("change_percent") ?: obj.dbl("change_percent"),
                alertCount = obj.int("alert_count", "triggered_count"),
                note = obj.str("note", "reason"),
            )
        }.filter { it.symbol.isNotBlank() }
    }

    suspend fun addWatchlistSymbol(symbol: String, name: String): Result<JsonObject> =
        postJson("/api/v1/monitor/watchlist", buildJsonObject {
            put("symbol", symbol)
            if (name.isNotBlank()) put("name", name)
        })

    suspend fun removeWatchlistSymbol(symbol: String): Result<Unit> =
        delete("/api/v1/monitor/watchlist/${URLEncoder.encode(symbol, "UTF-8")}")

    suspend fun fetchLimitUpOverview(): Result<LimitUpLadderOverview> =
        getJson("/api/v1/short-term/limit-up-ladder").map { root ->
            val data = root["data"]?.asObjectOrNull() ?: root
            val current = data["current"]?.asObjectOrNull() ?: data
            val out = mutableListOf<LimitUpTierStock>()
            current.extractArray("levels", "tiers").forEach { tierEl ->
                val tierObj = tierEl.asObjectOrNull() ?: return@forEach
                val levelStreak = tierObj.int("level", "streak").coerceAtLeast(1)
                tierObj.extractArray("stocks", "items").forEach { stEl ->
                    val st = stEl.asObjectOrNull() ?: return@forEach
                    val streak = st.int("streak", "limit_up_streak").takeIf { it > 0 } ?: levelStreak
                    out += LimitUpTierStock(
                        symbol = st.str("symbol"),
                        name = st.str("name"),
                        price = st.dbl("price"),
                        streak = streak,
                        streakLabel = st.str("streak_label").ifBlank { if (streak <= 1) "首板" else "${streak}连板" },
                        theme = st.str("primary_theme", "industry", "theme"),
                        changePercent = st.dbl("change_percent"),
                        limitTime = st.str("first_limit_time", "last_limit_time"),
                        amount = st.dbl("amount"),
                    )
                }
            }
            val concepts = data.extractArray("concept_heat", "industry_heat").mapNotNull { el ->
                el.asObjectOrNull()?.str("name")?.takeIf { it.isNotBlank() }
            }.take(8)
            LimitUpLadderOverview(
                tradeDate = current.str("trade_date"),
                limitUpCount = current.int("limit_up_count").takeIf { it > 0 } ?: out.size,
                boardCount = current.int("board_count"),
                firstBoardCount = current.int("first_board_count"),
                maxStreak = current.int("max_streak").takeIf { it > 0 } ?: (out.maxOfOrNull { it.streak } ?: 0),
                reopenedCount = current.int("reopened_count"),
                stocks = out.filter { it.symbol.isNotBlank() }.sortedWith(compareByDescending<LimitUpTierStock> { it.streak }.thenBy { it.limitTime }),
                hotConcepts = concepts,
            )
        }

    suspend fun fetchThemesOverview(): Result<List<ThemeSummaryRow>> = getJson("/api/v1/themes/overview").map { root ->
        root.extractArray("data", "themes", "items").mapNotNull { el ->
            val obj = el.asObjectOrNull() ?: return@mapNotNull null
            val leaders = obj["leaders"]?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull } ?: emptyList()
            val title = obj.str("name", "theme")
            ThemeSummaryRow(
                id = obj.str("id", "theme_id", "theme", "name"),
                name = title,
                changePercent = obj.dbl("change_percent"),
                risingNodes = obj.int("rising_nodes"),
                matchedNodes = obj.int("matched_nodes"),
                leaders = leaders,
            )
        }.filter { it.name.isNotBlank() }.sortedByDescending { it.changePercent }
    }

    suspend fun fetchSectorFlows(dimension: String = "industry"): Result<List<SectorFlowRow>> =
        getJson("/api/v1/market/sector-flows?dimension=$dimension&limit=30").map { root ->
            root.extractArray("data", "items").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                SectorFlowRow(
                    code = obj.str("code"),
                    name = obj.str("name"),
                    changePercent = obj.dbl("change_percent"),
                    mainNetInflow = obj.dbl("main_net_inflow"),
                    mainNetRatio = obj.dbl("main_net_inflow_ratio"),
                    fiveDayMainNet = obj.dbl("five_day_main_net_inflow"),
                )
            }.filter { it.name.isNotBlank() }
        }

    suspend fun fetchBillboard(): Result<List<BillboardRow>> =
        getJson("/api/v1/market/billboard").map { root ->
            root.extractArray("data", "items").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                BillboardRow(
                    tradeDate = obj.str("trade_date"),
                    symbol = obj.str("symbol"),
                    name = obj.str("name"),
                    closePrice = obj.dbl("close_price"),
                    changePercent = obj.dbl("change_percent"),
                    netAmount = obj.dbl("net_amount"),
                    reason = obj.str("reason"),
                    institutionBuyers = obj.int("institution_buyers"),
                )
            }.filter { it.symbol.isNotBlank() }
        }

    suspend fun fetchKLine(symbol: String, period: String = "day", limit: Int = 90): Result<List<KLineBar>> {
        val enc = URLEncoder.encode(symbol, "UTF-8")
        return getJson("/api/v1/quotes/kline?symbol=$enc&period=$period&limit=$limit").map { root ->
            root.extractArray("data", "lines", "items").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                KLineBar(
                    time = obj.str("time", "date"),
                    open = obj.dbl("open"),
                    high = obj.dbl("high"),
                    low = obj.dbl("low"),
                    close = obj.dbl("close"),
                    volume = obj.dbl("volume"),
                )
            }.filter { it.close > 0 }
        }
    }

    suspend fun suggestStocks(query: String): Result<List<StockSuggestionItem>> {
        val q = URLEncoder.encode(query.trim(), "UTF-8")
        return getJson("/api/v1/monitor/stock-suggest?q=$q").map { root ->
            root.extractArray("data", "items", "suggestions").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                StockSuggestionItem(
                    symbol = obj.str("symbol", "code"),
                    name = obj.str("name"),
                    market = obj.str("market", "asset_type"),
                )
            }.filter { it.symbol.isNotBlank() }
        }
    }

    // --- Stock Research & Portfolio ---

    suspend fun fetchStockResearchList(): Result<List<StockResearchItem>> =
        getJson("/api/v1/instruments/research").map { root ->
            root.extractArray("data").mapNotNull { parseResearchRecord(it.asObjectOrNull()) }
        }

    suspend fun fetchStockResearchDetail(id: String): Result<StockResearchItem?> =
        getJson("/api/v1/instruments/research/${URLEncoder.encode(id, "UTF-8")}").map { root ->
            parseResearchRecord(root["data"]?.asObjectOrNull() ?: root)
        }

    suspend fun createStockResearch(
        symbol: String,
        analysisLevel: String = "quantitative",
        purpose: String = "observe",
        horizon: String = "swing",
    ): Result<StockResearchItem> =
        postJson("/api/v1/instruments/research", buildJsonObject {
            put("symbol", symbol)
            put("analysis_level", analysisLevel)
            put("purpose", purpose)
            put("horizon", horizon)
        }).map { root ->
            parseResearchRecord(root["data"]?.asObjectOrNull() ?: root)
                ?: StockResearchItem(
                    id = "", symbol = symbol, name = symbol, status = "queued", stage = "",
                    level = analysisLevel, purpose = purpose, horizon = horizon, runtime = "eino",
                    model = "", headline = "已提交研究任务", decisionAction = "", thesis = "",
                    supportPoints = emptyList(), counterPoints = emptyList(), redFlags = emptyList(),
                    updatedAt = "", error = "",
                )
        }

    private fun parseResearchRecord(obj: JsonObject?): StockResearchItem? {
        if (obj == null) return null
        val req = obj["request"]?.asObjectOrNull()
        val analysis = obj["analysis"]?.asObjectOrNull()
        val report = analysis?.get("research_report")?.asObjectOrNull() ?: obj["report"]?.asObjectOrNull()
        val conclusion = analysis?.get("conclusion")?.asObjectOrNull()
        val profile = analysis?.get("profile")?.asObjectOrNull()
        val trend = analysis?.get("trend")?.asObjectOrNull()
        val scorecard = analysis?.get("scorecard")?.asObjectOrNull()
        val decision = report?.get("decision")?.asObjectOrNull()
        val thesisObj = report?.get("thesis")?.asObjectOrNull()

        val score = scorecard?.get("overall")?.jsonPrimitive?.intOrNull
            ?: obj["score"]?.jsonPrimitive?.intOrNull
        val profileTags = buildList {
            profile?.str("type_label")?.takeIf { it.isNotBlank() }?.let { add(it) }
            profile?.str("price_phase")?.takeIf { it.isNotBlank() }?.let { add(it) }
            profile?.str("market_role")?.takeIf { it.isNotBlank() }?.let { add(it) }
            profile?.get("tags")?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull }?.forEach { add(it) }
        }.distinct().take(5)

        val support = report?.get("support")?.asArrayOrNull()?.mapNotNull {
            it.asObjectOrNull()?.str("statement", "text", "summary")
        }?.filter { it.isNotBlank() }?.takeIf { it.isNotEmpty() }
            ?: trend?.get("reasons")?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull }?.filter { it.isNotBlank() }
            ?: emptyList()
        val counter = report?.get("counter")?.asArrayOrNull()?.mapNotNull {
            it.asObjectOrNull()?.str("statement", "text", "summary")
        }?.filter { it.isNotBlank() } ?: emptyList()
        val flags = report?.get("red_flags")?.asArrayOrNull()?.mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            val title = o.str("title", "item", "category")
            val detail = o.str("detail", "evidence", "summary")
            if (title.isNotBlank() && detail.isNotBlank()) "$title：$detail" else title.ifBlank { detail }
        }?.filter { it.isNotBlank() }?.takeIf { it.isNotEmpty() }
            ?: analysis?.get("risks")?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull }?.filter { it.isNotBlank() }
            ?: emptyList()

        val headline = report?.str("headline").orEmpty()
            .ifBlank { conclusion?.str("headline").orEmpty() }
            .ifBlank { obj.str("headline", "message", "summary") }
        val thesis = thesisObj?.str("statement", "text").orEmpty()
            .ifBlank { conclusion?.str("summary").orEmpty() }
            .ifBlank { scorecard?.str("summary").orEmpty() }
        val action = decision?.str("action", "stance", "summary").orEmpty()
            .ifBlank { conclusion?.str("action").orEmpty() }

        val tradingLogic = report?.get("trading_logic")?.asObjectOrNull()
        val tradingMainlines = tradingLogic?.get("mainlines")?.asArrayOrNull()?.mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            val n = o.str("name")
            val exp = o["explanation"]?.asObjectOrNull()?.str("text").orEmpty()
            if (n.isNotBlank() && exp.isNotBlank()) "$n：$exp" else n.ifBlank { exp }
        }?.filter { it.isNotBlank() } ?: emptyList()
        val catalysts = tradingLogic?.get("catalysts")?.asArrayOrNull()?.mapNotNull {
            it.asObjectOrNull()?.str("text")
        }?.filter { it.isNotBlank() } ?: emptyList()
        val valuationObj = report?.get("valuation")?.asObjectOrNull()
        val valuationSummary = valuationObj?.str("summary", "conclusion", "assessment").orEmpty()
        val pricePlan = decision?.get("price_plan")?.asObjectOrNull()
        val entryPlan = pricePlan?.str("entry_anchor").orEmpty()
        val stopPlan = pricePlan?.str("stop_anchor").orEmpty()
        val targetPlan = pricePlan?.str("target_anchor").orEmpty()
        val scenarios = report?.get("scenarios")?.asArrayOrNull()?.mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            val nm = o.str("name")
            val resp = o.str("response", "description")
            if (nm.isNotBlank() && resp.isNotBlank()) "$nm：$resp" else nm.ifBlank { resp }
        }?.filter { it.isNotBlank() } ?: emptyList()

        return StockResearchItem(
            id = obj.str("id", "analysis_id"),
            symbol = obj.str("symbol").ifBlank { analysis?.str("symbol").orEmpty() }.ifBlank { req?.str("symbol").orEmpty() },
            name = obj.str("name").ifBlank { analysis?.str("name").orEmpty() }.ifBlank { req?.str("symbol").orEmpty() },
            status = obj.str("status"),
            stage = obj.str("stage", "message"),
            level = obj.str("analysis_level").ifBlank { req?.str("analysis_level").orEmpty() }.ifBlank { report?.str("analysis_level").orEmpty() },
            purpose = req?.str("purpose").orEmpty(),
            horizon = req?.str("horizon").orEmpty(),
            runtime = report?.str("runtime").orEmpty(),
            model = report?.str("model").orEmpty(),
            score = score,
            profileTags = profileTags,
            trendStrength = trend?.str("strength").orEmpty(),
            trendPhase = trend?.str("phase", "setup").orEmpty(),
            supportPrice = trend?.dbl("support") ?: 0.0,
            resistancePrice = trend?.dbl("resistance") ?: 0.0,
            return20d = trend?.dbl("return_20d") ?: 0.0,
            headline = headline,
            decisionAction = action,
            thesis = thesis,
            supportPoints = support,
            counterPoints = counter,
            redFlags = flags,
            tradingMainlines = tradingMainlines,
            catalysts = catalysts,
            valuationSummary = valuationSummary,
            entryPlan = entryPlan,
            stopPlan = stopPlan,
            targetPlan = targetPlan,
            scenarios = scenarios,
            resumeAvailable = obj["resume_available"]?.jsonPrimitive?.booleanOrNull == true,
            updatedAt = obj.str("updated_at", "completed_at", "created_at"),
            error = obj.str("error"),
        )
    }

    suspend fun fetchPortfolioInspections(): Result<List<PortfolioInspectionItem>> =
        getJson("/api/v1/portfolio-inspections").map { root ->
            root.extractArray("data").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                val report = obj["report"]?.asObjectOrNull()
                val req = obj["request"]?.asObjectOrNull()
                val holdings = req?.get("holdings")?.asArrayOrNull()?.mapNotNull { h ->
                    val ho = h.asObjectOrNull() ?: return@mapNotNull null
                    ho.str("name").ifBlank { ho.str("symbol") }
                } ?: emptyList()
                PortfolioInspectionItem(
                    id = obj.str("id"),
                    status = obj.str("status"),
                    stage = obj.str("stage", "message"),
                    completedStocks = obj.int("completed_stocks"),
                    totalStocks = obj.int("total_stocks"),
                    totalScore = report?.get("total_score")?.jsonPrimitive?.doubleOrNull
                        ?: report?.get("weighted_score")?.jsonPrimitive?.doubleOrNull,
                    summary = report?.str("executive_summary", "headline", "summary").orEmpty().ifBlank { obj.str("message") },
                    updatedAt = obj.str("updated_at", "completed_at"),
                    holdings = holdings,
                )
            }
        }

    // --- Reviews & Mastery ---

    suspend fun fetchReviewPosts(): Result<List<ReviewPostItem>> =
        getJson("/api/v1/reviews/posts").map { root ->
            root.extractArray("data", "posts").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                ReviewPostItem(
                    id = obj.str("id"),
                    source = obj.str("source"),
                    authorName = obj.str("author_name").ifBlank { obj.str("source") },
                    title = obj.str("title"),
                    contentText = obj.str("content_text", "content"),
                    originalUrl = obj.str("original_url"),
                    publishedAt = obj.str("published_at", "fetched_at"),
                    aiSummary = obj.str("ai_summary"),
                    aiKeyPoints = obj["ai_key_points"]?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull } ?: emptyList(),
                )
            }
        }

    suspend fun fetchDailySummary(): Result<DailySummaryView?> =
        getJson("/api/v1/reviews/daily-summary").map { root ->
            val data = root["data"]?.asObjectOrNull() ?: return@map null
            val summary = data["summary"]?.asObjectOrNull() ?: data
            val exec = summary.str("executive_summary", "market_analysis")
            if (exec.isBlank() && summary.int("article_count") == 0) return@map null
            DailySummaryView(
                tradeDate = summary.str("trade_date"),
                articleCount = summary.int("article_count"),
                authorCount = summary.int("author_count"),
                executiveSummary = exec,
                marketRegime = summary.str("market_regime"),
                marketAnalysis = summary.str("market_analysis"),
                consensus = summary.extractArray("consensus").mapNotNull {
                    it.asObjectOrNull()?.str("viewpoint", "topic", "summary")
                },
                disagreements = summary.extractArray("disagreements").mapNotNull {
                    it.asObjectOrNull()?.str("topic", "summary", "bull_view")
                },
                scenarios = summary.extractArray("scenarios").mapNotNull {
                    it.asObjectOrNull()?.str("name", "condition", "plan")
                },
            )
        }

    suspend fun triggerDailySummary(): Result<JsonObject> = postJson("/api/v1/reviews/daily-summary")

    suspend fun triggerReviewSync(): Result<JsonObject> = postJson("/api/v1/reviews/sync")

    suspend fun importReviewUrl(url: String): Result<JsonObject> =
        postJson("/api/v1/reviews/import", buildJsonObject { put("url", url.trim()) })

    suspend fun fetchMasteryTraders(): Result<List<MasteryTraderItem>> =
        getJson("/api/v1/short-term/mastery").map { root ->
            val data = root["data"]?.asObjectOrNull() ?: root
            data.extractArray("traders", "items").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                MasteryTraderItem(
                    id = obj.str("id"),
                    name = obj.str("name"),
                    documentCount = obj.int("document_count"),
                    readingMinutes = obj.int("reading_minutes"),
                    tags = obj["tags"]?.asArrayOrNull()?.mapNotNull { it.jsonPrimitive.contentOrNull } ?: emptyList(),
                    quote = obj.str("quote"),
                )
            }.filter { it.name.isNotBlank() }
        }

    suspend fun fetchMasteryTraderDocs(traderId: String): Result<List<MasteryDocumentItem>> {
        val enc = URLEncoder.encode(traderId, "UTF-8")
        return getJson("/api/v1/short-term/mastery/trader?id=$enc").map { root ->
            val data = root["data"]?.asObjectOrNull() ?: root
            data.extractArray("documents").mapNotNull { el ->
                val obj = el.asObjectOrNull() ?: return@mapNotNull null
                MasteryDocumentItem(
                    id = obj.str("id"),
                    title = obj.str("title"),
                    content = obj.str("content"),
                )
            }
        }
    }

    // --- Settings, LLM, Skills & MCP ---

    suspend fun fetchLLMSettings(): Result<LLMSettingsSnapshot> = getJson("/api/v1/settings").map { root ->
        val data = root["data"]?.asObjectOrNull() ?: root
        val llm = data["llm"]?.asObjectOrNull()
        val apiKeyObj = llm?.get("api_key")?.asObjectOrNull()
        val agentObj = data["agent"]?.asObjectOrNull()
        LLMSettingsSnapshot(
            runtime = data.str("agent_runtime").ifBlank { "eino" },
            provider = llm?.str("provider").orEmpty().ifBlank { "deepseek" },
            baseUrl = llm?.str("base_url").orEmpty(),
            model = llm?.str("model").orEmpty(),
            apiMode = llm?.str("api_mode").orEmpty().ifBlank { "chat_completions" },
            apiKeyConfigured = apiKeyObj?.get("configured")?.jsonPrimitive?.booleanOrNull == true,
            apiKeyMasked = apiKeyObj?.str("masked").orEmpty(),
            agentConfigured = agentObj?.get("configured")?.jsonPrimitive?.booleanOrNull == true,
            agentAvailable = agentObj?.get("available")?.jsonPrimitive?.booleanOrNull == true,
            agentMessage = agentObj?.str("message").orEmpty(),
            configurationId = agentObj?.str("configuration_id").orEmpty(),
            activeProfileId = data.str("active_llm_profile_id"),
        )
    }

    suspend fun saveLLMSettings(
        runtime: String,
        provider: String,
        baseUrl: String,
        model: String,
        apiMode: String,
        apiKey: String?,
    ): Result<JsonObject> = putJson("/api/v1/settings", buildJsonObject {
        put("agent_runtime", runtime)
        put("llm", buildJsonObject {
            put("provider", provider)
            put("base_url", baseUrl.trim())
            put("model", model.trim())
            put("api_mode", apiMode)
            if (!apiKey.isNullOrBlank()) {
                put("api_key", apiKey.trim())
            }
        })
    })

    suspend fun testLLMConnection(): Result<String> = postJson("/api/v1/settings/llm/test").map { root ->
        val data = root["data"]?.asObjectOrNull() ?: root
        val model = data.str("model")
        val latency = data.int("latency_ms")
        val runtime = data.str("runtime").ifBlank { "eino" }
        "连接成功 · $runtime · $model · ${latency}ms"
    }

    suspend fun fetchAgentExtensions(): Result<AgentExtensionSnapshot> = getJson("/api/v1/settings/agent").map { root ->
        val data = root["data"]?.asObjectOrNull() ?: root
        val reasoningObj = data["reasoning"]?.asObjectOrNull()
        val options = reasoningObj?.extractArray("options")?.mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            o.str("value") to o.str("label").ifBlank { o.str("value") }
        } ?: emptyList()
        val skills = data.extractArray("skills").mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            AgentSkillItem(
                name = o.str("name"),
                description = o.str("description"),
                category = o.str("category"),
                enabled = o["enabled"]?.jsonPrimitive?.booleanOrNull == true,
            )
        }
        val mcps = data.extractArray("mcp_servers").mapNotNull { el ->
            val o = el.asObjectOrNull() ?: return@mapNotNull null
            AgentMcpItem(
                name = o.str("name"),
                transport = o.str("transport").ifBlank { "http" },
                url = o.str("url"),
                enabled = o["enabled"]?.jsonPrimitive?.booleanOrNull == true,
            )
        }
        AgentExtensionSnapshot(
            reasoningEffort = data.str("reasoning_effort").ifBlank { "default" },
            reasoningOptions = options,
            skills = skills,
            mcpServers = mcps,
        )
    }

    suspend fun saveAgentExtensions(
        reasoningEffort: String,
        skills: List<AgentSkillItem>,
        mcpServers: List<AgentMcpItem>,
    ): Result<JsonObject> = putJson("/api/v1/settings/agent", buildJsonObject {
        put("reasoning_effort", reasoningEffort)
        put("skills", buildJsonArray {
            skills.forEach { s ->
                add(buildJsonObject {
                    put("name", s.name)
                    put("enabled", s.enabled)
                })
            }
        })
        put("mcp_servers", buildJsonArray {
            mcpServers.forEach { m ->
                add(buildJsonObject {
                    put("name", m.name)
                    put("enabled", m.enabled)
                    put("transport", m.transport)
                    put("url", m.url)
                })
            }
        })
    })
}

private fun JsonElement.asObjectOrNull(): JsonObject? = this as? JsonObject
private fun JsonElement.asArrayOrNull(): JsonArray? = this as? JsonArray

private fun JsonObject.extractArray(vararg keys: String): List<JsonElement> {
    for (k in keys) {
        val el = this[k]
        if (el is JsonArray) return el
        if (el is JsonObject) {
            for (nestedKey in keys) {
                val nested = el[nestedKey]
                if (nested is JsonArray) return nested
            }
        }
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

private fun JsonObject.dbl(vararg keys: String): Double {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.doubleOrNull
        if (v != null) return v
    }
    return 0.0
}

private fun JsonObject.int(vararg keys: String): Int {
    for (k in keys) {
        val v = this[k]?.jsonPrimitive?.intOrNull
        if (v != null) return v
    }
    return 0
}
