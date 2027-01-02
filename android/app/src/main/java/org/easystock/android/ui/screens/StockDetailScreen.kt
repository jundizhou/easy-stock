package org.easystock.android.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.easystock.android.ui.components.ChangePill
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.InteractiveKLineChart
import org.easystock.android.ui.components.SectionHeader
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.components.formatAmountCN
import org.easystock.android.ui.components.priceToneColor
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AbnormalCalcSnapshot
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.KLineBar
import org.easystock.core.backend.LadderThemeAIResultView
import org.easystock.core.backend.StockQuoteDetail
import org.easystock.core.backend.StockResearchItem

@Composable
fun StockDetailScreen(
    symbol: String,
    initialName: String,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
    onBack: () -> Unit,
    onOpenResonance: (symbol: String) -> Unit,
    onAskAI: (prompt: String, analysisId: String?) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var quote by remember(symbol) { mutableStateOf<StockQuoteDetail?>(null) }
    var period by remember(symbol) { mutableStateOf("day") }
    var bars by remember(symbol) { mutableStateOf<List<KLineBar>>(emptyList()) }
    var klineLoading by remember(symbol) { mutableStateOf(true) }
    var isWatched by remember(symbol) { mutableStateOf(false) }

    // Inline algorithmic widgets: Abnormal Deviation Calculator + AI Theme Attribution
    var abnormalCalc by remember(symbol) { mutableStateOf<AbnormalCalcSnapshot?>(null) }
    var themeAI by remember(symbol) { mutableStateOf<LadderThemeAIResultView?>(null) }
    var themeAIBusy by remember(symbol) { mutableStateOf(false) }

    var selectedLevel by remember { mutableStateOf("quantitative") }
    var selectedPurpose by remember { mutableStateOf("observe") }
    var research by remember(symbol) { mutableStateOf<StockResearchItem?>(null) }
    var researchBusy by remember(symbol) { mutableStateOf(false) }
    var statusNotice by remember(symbol) { mutableStateOf<String?>(null) }
    var verifySummary by remember(symbol) { mutableStateOf<String?>(null) }

    LaunchedEffect(symbol) {
        apiClient.fetchRealtimeQuote(symbol).onSuccess { quote = it }
        apiClient.fetchMonitorWatchlist().onSuccess { list ->
            isWatched = list.any { it.symbol.equals(symbol, ignoreCase = true) }
        }
        algoClient.calcMonitorAbnormal(symbol).onSuccess { abnormalCalc = it }
        apiClient.fetchStockResearchList().onSuccess { list ->
            val match = list.firstOrNull { it.symbol.equals(symbol, ignoreCase = true) }
            if (match != null) {
                research = match
                if (match.id.isNotBlank()) {
                    apiClient.fetchStockResearchDetail(match.id).onSuccess { full ->
                        if (full != null) research = full
                    }
                }
            }
        }
    }

    LaunchedEffect(symbol, period) {
        klineLoading = true
        apiClient.fetchKLine(symbol, period, 90).onSuccess { bars = it }
        klineLoading = false
    }

    LaunchedEffect(research?.id, research?.status) {
        val current = research ?: return@LaunchedEffect
        if (current.id.isBlank()) return@LaunchedEffect
        if (current.status in setOf("queued", "running", "pending", "collecting", "analyzing")) {
            researchBusy = true
            delay(2_500)
            apiClient.fetchStockResearchDetail(current.id).onSuccess { updated ->
                if (updated != null) research = updated
            }
        } else {
            researchBusy = false
        }
    }

    val displayName = quote?.name?.takeIf { it.isNotBlank() } ?: initialName.ifBlank { symbol }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        // Header
        Row(
            modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 6.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.textPrimary)
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(displayName, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                Text(symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
            }
            IconButton(
                onClick = {
                    scope.launch {
                        if (isWatched) {
                            apiClient.removeWatchlistSymbol(symbol).onSuccess {
                                isWatched = false
                                statusNotice = "已移出自选"
                            }
                        } else {
                            apiClient.addWatchlistSymbol(symbol, displayName).onSuccess {
                                isWatched = true
                                statusNotice = "已加入自选盯盘"
                            }
                        }
                    }
                },
            ) {
                Icon(
                    imageVector = if (isWatched) Icons.Filled.Star else Icons.Outlined.StarBorder,
                    contentDescription = "自选",
                    tint = if (isWatched) c.accentAmber else c.textSecondary,
                )
            }
            IconButton(
                onClick = {
                    val prompt = "请基于可核验行情、财务与公告证据，拆解 $displayName（$symbol）的核心驱动、估值锚点与风险排雷项。"
                    onAskAI(prompt, research?.id?.takeIf { it.isNotBlank() })
                },
            ) {
                Icon(Icons.Outlined.AutoAwesome, contentDescription = "问 AI", tint = c.brand)
            }
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 1. Hero Quote Card
            item {
                val latestPrice = quote?.price?.takeIf { it > 0 } ?: bars.lastOrNull()?.close ?: 0.0
                val changePct = quote?.changePercent ?: 0.0
                val tone = priceToneColor(changePct)
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                            Column {
                                Text(
                                    text = if (latestPrice > 0) "%.2f".format(latestPrice) else "--",
                                    fontSize = 30.sp,
                                    fontWeight = FontWeight.Bold,
                                    color = tone,
                                    style = TextStyle(fontFeatureSettings = "tnum"),
                                )
                                quote?.let { q ->
                                    Text("%+.2f  (%+.2f%%)".format(q.change, q.changePercent), fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = tone, style = TextStyle(fontFeatureSettings = "tnum"))
                                }
                            }
                            ChangePill(changePct, minWidth = 82.dp)
                        }
                        HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            val ref = quote?.prevClose?.takeIf { it > 0 } ?: 0.0
                            val openVal = quote?.open?.takeIf { it > 0 }
                            val highVal = quote?.high?.takeIf { it > 0 }
                            val lowVal = quote?.low?.takeIf { it > 0 }
                            QuoteGridMetric("今开", openVal?.let { "%.2f".format(it) } ?: "--", if (openVal != null && ref > 0) priceToneColor(openVal - ref) else null)
                            QuoteGridMetric("最高", highVal?.let { "%.2f".format(it) } ?: "--", if (highVal != null && ref > 0) priceToneColor(highVal - ref) else c.up)
                            QuoteGridMetric("最低", lowVal?.let { "%.2f".format(it) } ?: "--", if (lowVal != null && ref > 0) priceToneColor(lowVal - ref) else c.down)
                            QuoteGridMetric("成交额", formatAmountCN(quote?.amount ?: 0.0))
                        }
                    }
                }
            }

            // 2. Interactive Candlestick Chart
            item {
                InteractiveKLineChart(
                    bars = bars,
                    period = period,
                    loading = klineLoading,
                    onPeriodChange = { period = it },
                )
            }

            // 3. Inline Algorithmic Diagnostics Bar (Abnormal 3/10/30d Deviation + Resonance + AI Theme)
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                            Text("算法工具 · 异动红线与联动共振", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                            abnormalCalc?.let { ab ->
                                if (ab.level.isNotBlank()) {
                                    TagBadge(abnormalLevelLabel(ab.level), abnormalLevelBg(ab.level), abnormalLevelColor(ab.level))
                                }
                            }
                        }

                        abnormalCalc?.windows?.takeIf { it.isNotEmpty() }?.let { wins ->
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                wins.forEach { w ->
                                    Column(
                                        modifier = Modifier
                                            .weight(1f)
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(c.surfaceMuted)
                                            .padding(horizontal = 8.dp, vertical = 6.dp),
                                    ) {
                                        Text(w.label, fontSize = 10.sp, color = c.textMuted)
                                        Text(
                                            text = "%+.1f%%".format(w.dev),
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.Bold,
                                            color = if (w.progress >= 1.0) c.up else if (w.progress >= 0.7) c.accentAmber else c.textPrimary,
                                            style = TextStyle(fontFeatureSettings = "tnum"),
                                        )
                                        if (w.triggerPrice > 0) {
                                            Text("触 ${"%.2f".format(w.triggerPrice)}", fontSize = 10.sp, color = c.textSecondary, style = TextStyle(fontFeatureSettings = "tnum"))
                                        }
                                    }
                                }
                            }
                        }

                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(c.brandSoft)
                                    .clickable { onOpenResonance(symbol) }
                                    .padding(vertical = 8.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text("查联动共振股", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.brand)
                            }
                            Box(
                                modifier = Modifier
                                    .weight(1f)
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(c.accentJadeSoft)
                                    .clickable(enabled = !themeAIBusy) {
                                        scope.launch {
                                            themeAIBusy = true
                                            algoClient.triggerLadderThemeAI(symbol, displayName)
                                                .onSuccess { themeAI = it }
                                                .onFailure { statusNotice = "题材识别失败：${it.message}" }
                                            themeAIBusy = false
                                        }
                                    }
                                    .padding(vertical = 8.dp),
                                contentAlignment = Alignment.Center,
                            ) {
                                Text(if (themeAIBusy) "AI 识别中…" else "AI 上涨题材归因", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.accentJade)
                            }
                        }

                        themeAI?.let { res ->
                            if (res.themes.isNotEmpty() || res.reason.isNotBlank() || res.error.isNotBlank()) {
                                Column(
                                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.surfaceMuted).padding(9.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    if (res.themes.isNotEmpty()) {
                                        Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                                            res.themes.take(4).forEach { TagBadge("#$it", c.brandSoft, c.brand) }
                                        }
                                    }
                                    if (res.reason.isNotBlank()) Text(res.reason, fontSize = 12.sp, color = c.textSecondary, lineHeight = 17.sp)
                                    if (res.error.isNotBlank()) Text(res.error, fontSize = 11.sp, color = c.up)
                                }
                            }
                        }
                    }
                }
            }

            // 4. Buyer-Side Research Launcher
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(title = "买方个股 / ETF 研究", subtitle = "Eino 纯 Go 引擎")

                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                            listOf("quantitative" to "量化速览", "quick" to "快速研判", "standard" to "标准研究", "deep" to "深度排雷").forEach { (key, label) ->
                                val active = selectedLevel == key
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (active) c.brandSoft else c.surfaceMuted)
                                        .clickable { selectedLevel = key }
                                        .padding(vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(label, fontSize = 12.sp, fontWeight = if (active) FontWeight.Bold else FontWeight.Medium, color = if (active) c.brand else c.textSecondary)
                                }
                            }
                        }

                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                            listOf("observe" to "观察跟踪", "new_position" to "准备新开仓", "holding" to "已有持仓").forEach { (key, label) ->
                                val active = selectedPurpose == key
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (active) c.accentJadeSoft else c.surfaceMuted)
                                        .clickable { selectedPurpose = key }
                                        .padding(vertical = 7.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(label, fontSize = 11.sp, fontWeight = if (active) FontWeight.Bold else FontWeight.Medium, color = if (active) c.accentJade else c.textSecondary)
                                }
                            }
                        }

                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            Button(
                                onClick = {
                                    scope.launch {
                                        researchBusy = true
                                        verifySummary = null
                                        statusNotice = if (selectedLevel == "quantitative") "正在计算客观量化快照（免 Key）…" else "已提交本地 Eino 买方研究…"
                                        apiClient.createStockResearch(symbol = symbol, analysisLevel = selectedLevel, purpose = selectedPurpose)
                                            .onSuccess { item ->
                                                research = item
                                                statusNotice = null
                                            }
                                            .onFailure { err ->
                                                researchBusy = false
                                                statusNotice = err.message ?: "启动研究失败"
                                            }
                                    }
                                },
                                enabled = !researchBusy,
                                modifier = Modifier.weight(1f),
                                shape = RoundedCornerShape(10.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                            ) {
                                if (researchBusy) {
                                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = Color.White)
                                    Spacer(Modifier.width(8.dp))
                                    Text("研究进行中…", fontWeight = FontWeight.SemiBold)
                                } else {
                                    Text(
                                        text = if (selectedLevel == "quantitative") "立即生成量化速览（免 Key）" else "发起本地买方 AI 研究",
                                        fontWeight = FontWeight.SemiBold,
                                    )
                                }
                            }
                            if (researchBusy && !research?.id.isNullOrBlank()) {
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(c.upSoft)
                                        .clickable {
                                            scope.launch {
                                                algoClient.cancelStockResearch(research!!.id).onSuccess {
                                                    researchBusy = false
                                                    statusNotice = "已停止研究任务"
                                                }
                                            }
                                        }
                                        .padding(horizontal = 12.dp, vertical = 12.dp),
                                ) {
                                    Text("停止", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.up)
                                }
                            }
                        }

                        statusNotice?.let { msg ->
                            Text(msg, fontSize = 12.sp, color = if (msg.contains("失败") || msg.contains("错误")) c.up else c.brand)
                        }
                    }
                }
            }

            // 5. Full Native Research Report Card (Quant + AI Trading Logic + Valuation + Anchors + Verify/Resume)
            research?.let { rep ->
                item {
                    FinanceCard {
                        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                    TagBadge(levelLabel(rep.level), c.brandSoft, c.brand)
                                    TagBadge(statusLabel(rep.status), if (rep.status == "failed") c.upSoft else c.accentJadeSoft, if (rep.status == "failed") c.up else c.accentJade)
                                    if (rep.runtime.isNotBlank()) TagBadge(rep.runtime.uppercase(), c.surfaceMuted, c.textSecondary)
                                }
                                if (rep.decisionAction.isNotBlank()) TagBadge(rep.decisionAction, c.accentAmberSoft, c.accentAmber)
                            }

                            if (rep.score != null || rep.supportPrice > 0 || rep.resistancePrice > 0) {
                                Row(
                                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.surfaceMuted).padding(horizontal = 12.dp, vertical = 10.dp),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                ) {
                                    rep.score?.let { QuoteGridMetric("量化综合", "${it}分", if (it >= 65) c.up else c.brand) }
                                    if (rep.supportPrice > 0) QuoteGridMetric("参考支撑", "%.2f".format(rep.supportPrice), c.down)
                                    if (rep.resistancePrice > 0) QuoteGridMetric("参考阻力", "%.2f".format(rep.resistancePrice), c.up)
                                    if (rep.return20d != 0.0) QuoteGridMetric("20日涨跌", "%+.1f%%".format(rep.return20d), priceToneColor(rep.return20d))
                                }
                            }

                            if (rep.profileTags.isNotEmpty()) {
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    rep.profileTags.take(4).forEach { TagBadge(it, c.brandSoft, c.brand) }
                                }
                            }

                            if (rep.error.isNotBlank()) Text("执行异常：${rep.error}", fontSize = 12.sp, color = c.up)
                            if (rep.headline.isNotBlank()) Text(rep.headline, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, lineHeight = 22.sp)
                            if (rep.thesis.isNotBlank()) Text(rep.thesis, fontSize = 13.sp, color = c.textSecondary, lineHeight = 20.sp)

                            // Trading Logic & Valuation
                            if (rep.tradingMainlines.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text("交易主线与驱动逻辑", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.brand)
                                    rep.tradingMainlines.take(4).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary, lineHeight = 18.sp) }
                                }
                            }
                            if (rep.valuationSummary.isNotBlank()) {
                                Column(modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.surfaceMuted).padding(10.dp)) {
                                    Text("估值锚点评估", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                    Text(rep.valuationSummary, fontSize = 12.sp, color = c.textSecondary, lineHeight = 18.sp)
                                }
                            }

                            // Anchored Price Plan
                            if (rep.entryPlan.isNotBlank() || rep.stopPlan.isNotBlank() || rep.targetPlan.isNotBlank()) {
                                Column(
                                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.brandSoft.copy(alpha = 0.45f)).padding(10.dp),
                                    verticalArrangement = Arrangement.spacedBy(3.dp),
                                ) {
                                    Text("买卖锚点计划", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.brand)
                                    if (rep.entryPlan.isNotBlank()) Text("入场参考：${rep.entryPlan}", fontSize = 12.sp, color = c.textPrimary)
                                    if (rep.stopPlan.isNotBlank()) Text("止损防守：${rep.stopPlan}", fontSize = 12.sp, color = c.up)
                                    if (rep.targetPlan.isNotBlank()) Text("目标观察：${rep.targetPlan}", fontSize = 12.sp, color = c.accentJade)
                                }
                            }

                            if (rep.scenarios.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text("多情景推演", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                    rep.scenarios.take(4).forEach { Text("• $it", fontSize = 12.sp, color = c.textSecondary, lineHeight = 18.sp) }
                                }
                            }

                            if (rep.supportPoints.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text("支持依据", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.accentJade)
                                    rep.supportPoints.take(5).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary, lineHeight = 18.sp) }
                                }
                            }
                            if (rep.counterPoints.isNotEmpty()) {
                                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                    Text("反证与分歧", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.accentAmber)
                                    rep.counterPoints.take(4).forEach { Text("• $it", fontSize = 12.sp, color = c.textSecondary, lineHeight = 18.sp) }
                                }
                            }
                            if (rep.redFlags.isNotEmpty()) {
                                Column(
                                    modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.upSoft).padding(10.dp),
                                    verticalArrangement = Arrangement.spacedBy(4.dp),
                                ) {
                                    Text("买方排雷提醒", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.up)
                                    rep.redFlags.take(5).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary, lineHeight = 18.sp) }
                                }
                            }

                            // Lifecycle actions: Verify Conditions / Resume Interrupted
                            if (rep.id.isNotBlank() && !researchBusy) {
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                                    Box(
                                        modifier = Modifier
                                            .weight(1f)
                                            .clip(RoundedCornerShape(8.dp))
                                            .background(c.surfaceMuted)
                                            .border(0.5.dp, c.border, RoundedCornerShape(8.dp))
                                            .clickable {
                                                scope.launch {
                                                    verifySummary = "正在核验研究触发条件…"
                                                    algoClient.verifyStockResearch(rep.id)
                                                        .onSuccess { verifySummary = it }
                                                        .onFailure { verifySummary = "核验提示：${it.message}" }
                                                }
                                            }
                                            .padding(vertical = 8.dp),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Text("核验研究条件", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.brand)
                                    }
                                    if (rep.resumeAvailable) {
                                        Box(
                                            modifier = Modifier
                                                .weight(1f)
                                                .clip(RoundedCornerShape(8.dp))
                                                .background(c.accentAmberSoft)
                                                .clickable {
                                                    scope.launch {
                                                        researchBusy = true
                                                        algoClient.resumeStockResearch(rep.id)
                                                            .onSuccess {
                                                                apiClient.fetchStockResearchDetail(rep.id).onSuccess { if (it != null) research = it }
                                                            }
                                                            .onFailure {
                                                                researchBusy = false
                                                                statusNotice = "续跑失败：${it.message}"
                                                            }
                                                    }
                                                }
                                                .padding(vertical = 8.dp),
                                            contentAlignment = Alignment.Center,
                                        ) {
                                            Text("断点续跑", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.accentAmber)
                                        }
                                    }
                                }
                            }
                            verifySummary?.let { Text(it, fontSize = 12.sp, color = c.accentJade, lineHeight = 18.sp) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun QuoteGridMetric(label: String, value: String, valueColor: Color? = null) {
    val c = LocalEasyStockColors.current
    Column {
        Text(label, fontSize = 11.sp, color = c.textMuted)
        Spacer(Modifier.height(2.dp))
        Text(
            text = value,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = valueColor ?: c.textPrimary,
            style = TextStyle(fontFeatureSettings = "tnum"),
        )
    }
}

internal fun levelLabel(level: String): String = when (level.lowercase()) {
    "quantitative", "quant" -> "量化速览"
    "quick" -> "快速研判"
    "standard" -> "标准研究"
    "deep" -> "深度研究"
    else -> level.ifBlank { "研究" }
}

internal fun statusLabel(status: String): String = when (status.lowercase()) {
    "completed", "succeeded" -> "已完成"
    "running", "queued", "pending", "collecting", "analyzing" -> "运行中"
    "failed" -> "已中断"
    "cancelled" -> "已取消"
    else -> status.ifBlank { "就绪" }
}
