package org.easystock.android.ui.screens

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Calculate
import androidx.compose.material.icons.outlined.Radar
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.async
import kotlinx.coroutines.launch
import org.easystock.android.ui.components.ChangePill
import org.easystock.android.ui.components.EmptyStateBox
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.SectionHeader
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.components.priceToneColor
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AbnormalCalcSnapshot
import org.easystock.core.backend.AbnormalStockRow
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendEndpoint
import org.easystock.core.backend.EmotionHistorySnapshot
import org.easystock.core.backend.LadderMainlineAIView
import org.easystock.core.backend.RadarSignalRow
import org.easystock.core.backend.ResonanceCandidateItem
import org.easystock.core.backend.ResonanceScanSnapshot

// ============================================================================
// 1. Short-Term Emotion Cycle Sparkline + Ladder Mainline AI Card
// ============================================================================

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EmotionCycleAndMainlineCard(
    emotionHistory: EmotionHistorySnapshot?,
    mainlineAI: LadderMainlineAIView?,
    mainlineBusy: Boolean,
    mainlineNotice: String?,
    onTriggerMainlineAI: () -> Unit,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        // Emotion Cycle Curve Card
        emotionHistory?.let { hist ->
            val latest = hist.latest
            val pts = hist.points.takeLast(20)
            if (latest != null || pts.isNotEmpty()) {
                FinanceCard {
                    Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text("短线情绪周期", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                if (!latest?.phase.isNullOrBlank()) {
                                    TagBadge(latest!!.phase, c.upSoft, c.up)
                                }
                            }
                            val displayScore = hist.intradayScore ?: latest?.score ?: 0.0
                            Text(
                                text = "%.1f 分".format(displayScore),
                                fontSize = 16.sp,
                                fontWeight = FontWeight.Bold,
                                color = if (displayScore >= 60) c.up else if (displayScore <= 35) c.down else c.accentAmber,
                                style = TextStyle(fontFeatureSettings = "tnum"),
                            )
                        }

                        if (pts.size >= 2) {
                            Canvas(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(72.dp),
                            ) {
                                val w = size.width
                                val h = size.height
                                // 25 / 50 / 75 reference lines
                                listOf(0.25f, 0.5f, 0.75f).forEach { ratio ->
                                    val y = h * (1f - ratio)
                                    drawLine(c.divider, Offset(0f, y), Offset(w, y), strokeWidth = 1f)
                                }
                                val path = Path()
                                val step = w / (pts.size - 1).coerceAtLeast(1)
                                pts.forEachIndexed { idx, p ->
                                    val x = idx * step
                                    val y = h - (p.score.coerceIn(0.0, 100.0).toFloat() / 100f) * (h - 10f) - 5f
                                    if (idx == 0) path.moveTo(x, y) else path.lineTo(x, y)
                                }
                                drawPath(path, color = c.brand, style = Stroke(width = 3f))
                                pts.lastOrNull()?.let { last ->
                                    val ly = h - (last.score.coerceIn(0.0, 100.0).toFloat() / 100f) * (h - 10f) - 5f
                                    drawCircle(c.up, radius = 6f, center = Offset(w, ly))
                                }
                            }
                        }

                        latest?.let { pt ->
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                ScoreMiniChip("热度", pt.heat, c.up)
                                ScoreMiniChip("赚钱", pt.profit, c.accentAmber)
                                ScoreMiniChip("结构", pt.structure, c.brand)
                                ScoreMiniChip("炸板率", pt.finalBreakRate, c.down, suffix = "%")
                            }
                        }
                        if (hist.intradaySummary.isNotBlank()) {
                            Text(hist.intradaySummary, fontSize = 11.sp, color = c.textSecondary, lineHeight = 16.sp)
                        }
                    }
                }
            }
        }

        // Ladder Mainline AI Card
        FinanceCard {
            Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Icon(Icons.Outlined.AutoAwesome, contentDescription = null, tint = c.brand, modifier = Modifier.size(16.dp))
                        Text("连板主线 AI 研判", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                        if (!mainlineAI?.regimeLabel.isNullOrBlank()) {
                            TagBadge(mainlineAI!!.regimeLabel, c.brandSoft, c.brand)
                        }
                    }
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(7.dp))
                            .background(c.brandSoft)
                            .clickable(enabled = !mainlineBusy, onClick = onTriggerMainlineAI)
                            .padding(horizontal = 10.dp, vertical = 5.dp),
                    ) {
                        Text(
                            text = if (mainlineBusy) "研判中…" else "AI 研判主线",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.brand,
                        )
                    }
                }

                if (!mainlineNotice.isNullOrBlank()) {
                    Text(mainlineNotice, fontSize = 12.sp, color = c.brand)
                }

                if (mainlineAI != null && mainlineAI.error.isNotBlank()) {
                    Text(mainlineAI.error, fontSize = 12.sp, color = c.up)
                }

                if (mainlineAI != null && (mainlineAI.headline.isNotBlank() || mainlineAI.mainlines.isNotEmpty())) {
                    if (mainlineAI.headline.isNotBlank()) {
                        Text(mainlineAI.headline, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary, lineHeight = 19.sp)
                    }
                    mainlineAI.mainlines.take(3).forEach { ml ->
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(c.surfaceMuted)
                                .padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text(ml.name, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                if (ml.lifecycle.isNotBlank()) TagBadge(ml.lifecycle, c.upSoft, c.up)
                                if (ml.catalystGrade.isNotBlank()) TagBadge("催化 ${ml.catalystGrade}", c.accentAmberSoft, c.accentAmber)
                            }
                            if (ml.thesis.isNotBlank()) {
                                Text(ml.thesis, fontSize = 12.sp, color = c.textSecondary, lineHeight = 17.sp)
                            }
                            if (ml.roles.isNotEmpty()) {
                                FlowRow(
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    ml.roles.forEach { role ->
                                        Row(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .background(c.surface)
                                                .border(0.5.dp, c.border, RoundedCornerShape(6.dp))
                                                .clickable { if (role.symbol.isNotBlank()) onSelectStock(role.symbol, role.name) }
                                                .padding(horizontal = 7.dp, vertical = 4.dp),
                                            horizontalArrangement = Arrangement.spacedBy(4.dp),
                                        ) {
                                            Text(role.roleLabel, fontSize = 10.sp, fontWeight = FontWeight.Bold, color = c.brand)
                                            Text(role.name.ifBlank { role.symbol }, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                        }
                                    }
                                }
                            }
                        }
                    }
                    if (mainlineAI.rotationWatch.isNotBlank()) {
                        Text("轮动观察：${mainlineAI.rotationWatch}", fontSize = 11.sp, color = c.textSecondary)
                    }
                } else {
                    Text(
                        "基于涨停梯队、封单与市场情绪，由 Eino 一键识别当前主线格局、空间龙、容量核心与失效信号。",
                        fontSize = 12.sp,
                        color = c.textMuted,
                    )
                }
            }
        }
    }
}

@Composable
private fun ScoreMiniChip(label: String, value: Double, color: Color, suffix: String = "") {
    val c = LocalEasyStockColors.current
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            text = "%.1f%s".format(value, suffix),
            fontSize = 13.sp,
            fontWeight = FontWeight.Bold,
            color = color,
            style = TextStyle(fontFeatureSettings = "tnum"),
        )
        Text(label, fontSize = 10.sp, color = c.textMuted)
    }
}

// ============================================================================
// 2. Intraday & Daily Resonance Scanner
// ============================================================================

@Composable
fun ResonanceScanView(
    endpoint: BackendEndpoint?,
    algoClient: AlgorithmApiClient,
    initialSymbol: String = "000300.SH",
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var symbolInput by remember(initialSymbol) { mutableStateOf(initialSymbol) }
    var dailyMode by remember { mutableStateOf(true) }
    var scopeMode by remember { mutableStateOf("market") }
    var orthogonal by remember { mutableStateOf(true) }
    var result by remember { mutableStateOf<ResonanceScanSnapshot?>(null) }
    var loading by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    fun runScan(sym: String = symbolInput) {
        if (endpoint == null || sym.isBlank()) return
        scope.launch {
            loading = true
            errorMsg = null
            algoClient.scanResonance(
                symbol = sym.trim(),
                daily = dailyMode,
                scope = scopeMode,
                orthogonal = orthogonal,
            ).onSuccess { result = it }.onFailure { errorMsg = it.message }
            loading = false
        }
    }

    LaunchedEffect(endpoint, initialSymbol) { runScan(initialSymbol) }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        // Control header
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(9.dp))
                        .background(c.surfaceMuted)
                        .border(0.5.dp, c.border, RoundedCornerShape(9.dp))
                        .padding(horizontal = 10.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Icon(Icons.Outlined.Search, contentDescription = null, tint = c.textMuted, modifier = Modifier.size(16.dp))
                    BasicTextField(
                        value = symbolInput,
                        onValueChange = { symbolInput = it },
                        singleLine = true,
                        textStyle = TextStyle(fontSize = 13.sp, color = c.textPrimary, fontFeatureSettings = "tnum"),
                        cursorBrush = SolidColor(c.brand),
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(9.dp))
                        .background(c.brand)
                        .clickable(enabled = !loading && symbolInput.isNotBlank()) { runScan() }
                        .padding(horizontal = 14.dp, vertical = 9.dp),
                ) {
                    Text(if (loading) "扫描中" else "扫描共振", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = Color.White)
                }
            }

            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                FilterToggleChip(if (dailyMode) "日线共振 ✓" else "日线共振", dailyMode) { dailyMode = true; runScan() }
                FilterToggleChip(if (!dailyMode) "分时共振 ✓" else "分时共振", !dailyMode) { dailyMode = false; runScan() }
                FilterToggleChip(if (scopeMode == "sector") "同板块" else "全市场", scopeMode == "sector") {
                    scopeMode = if (scopeMode == "market") "sector" else "market"
                    runScan()
                }
                FilterToggleChip(if (orthogonal) "剥离大盘 ✓" else "原始相关", orthogonal) {
                    orthogonal = !orthogonal
                    runScan()
                }
            }
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        if (loading && result == null) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
                    Text("正在计算四维共振矩阵与领涨滞后关系…", fontSize = 12.sp, color = c.textMuted)
                }
            }
            return
        }

        if (!errorMsg.isNullOrBlank()) {
            Text(errorMsg!!, fontSize = 12.sp, color = c.up, modifier = Modifier.padding(14.dp))
        }

        val snap = result
        if (snap == null || (snap.items.isEmpty() && snap.seesawItems.isEmpty())) {
            Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                EmptyStateBox(
                    title = "暂无共振结果",
                    subtitle = snap?.note?.ifBlank { "输入 6 位代码（如 300750.SZ 或 000688.SH）点击扫描共振" } ?: "输入代码后点击扫描",
                    actionLabel = "扫描 宁德时代 日线共振",
                    onAction = { symbolInput = "300750.SZ"; dailyMode = true; runScan("300750.SZ") },
                )
            }
            return
        }

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(14.dp),
            verticalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text("基准：${snap.targetName} (${snap.targetSymbol})", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                            Text("扫描 ${snap.universeCount} 只 · ${snap.computeMs}ms", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                        }
                        if (snap.note.isNotBlank()) {
                            Text(snap.note, fontSize = 11.sp, color = c.textSecondary)
                        }
                    }
                }
            }

            if (snap.items.isNotEmpty()) {
                item { SectionHeader(title = "正向共振 Top 标的", subtitle = "${snap.items.size}只") }
                items(snap.items, key = { "pos-${it.symbol}" }) { cand ->
                    ResonanceCandidateCard(cand, onSelectStock)
                }
            }

            if (snap.seesawItems.isNotEmpty()) {
                item { SectionHeader(title = "跷跷板负相关标的", subtitle = "${snap.seesawItems.size}只") }
                items(snap.seesawItems.take(6), key = { "neg-${it.symbol}" }) { cand ->
                    ResonanceCandidateCard(cand, onSelectStock)
                }
            }
        }
    }
}

@Composable
private fun ResonanceCandidateCard(
    cand: ResonanceCandidateItem,
    onSelectStock: (String, String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    FinanceCard(onClick = { onSelectStock(cand.symbol, cand.name) }) {
        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(modifier = Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(cand.name, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                        if (cand.role.isNotBlank()) TagBadge(cand.role, c.brandSoft, c.brand)
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(cand.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                        if (cand.industry.isNotBlank()) Text(cand.industry, fontSize = 11.sp, color = c.textSecondary)
                    }
                }
                Column(horizontalAlignment = Alignment.End, modifier = Modifier.padding(end = 10.dp)) {
                    Text(
                        text = "共振 ${cand.sessionScore}",
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Bold,
                        color = if (cand.sessionScore >= 70) c.up else c.brand,
                        style = TextStyle(fontFeatureSettings = "tnum"),
                    )
                    Text(
                        text = "相关 ${"%.2f".format(cand.signedCorr)}",
                        fontSize = 10.sp,
                        color = c.textMuted,
                        style = TextStyle(fontFeatureSettings = "tnum"),
                    )
                }
                ChangePill(cand.changePercent)
            }
            if (cand.asymmetryLabel.isNotBlank() || cand.volumeStatus.isNotBlank() || cand.sharedThemes.isNotEmpty()) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (cand.asymmetryLabel.isNotBlank()) TagBadge(cand.asymmetryLabel, c.accentAmberSoft, c.accentAmber)
                    if (cand.volumeStatus.isNotBlank()) TagBadge(cand.volumeStatus, c.surfaceMuted, c.textSecondary)
                    cand.sharedThemes.take(2).forEach { TagBadge("#$it", c.accentJadeSoft, c.accentJade) }
                }
            }
        }
    }
}

// ============================================================================
// 4. A-Share Abnormal Deviation Engine + Single-Stock Calculator + Live Radar
// ============================================================================

@Composable
fun AbnormalMonitorView(
    endpoint: BackendEndpoint?,
    algoClient: AlgorithmApiClient,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var subMode by remember { mutableIntStateOf(0) } // 0: 偏离红线+计算器, 1: 盘中异动, 2: 实时雷达
    var calcSymbol by remember { mutableStateOf("") }
    var calcResult by remember { mutableStateOf<AbnormalCalcSnapshot?>(null) }
    var calcBusy by remember { mutableStateOf(false) }

    var deviationList by remember { mutableStateOf<List<AbnormalStockRow>>(emptyList()) }
    var allAbnormalList by remember { mutableStateOf<List<AbnormalStockRow>>(emptyList()) }
    var radarList by remember { mutableStateOf<List<RadarSignalRow>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }
    var errorMsg by remember { mutableStateOf<String?>(null) }

    fun reload() {
        if (endpoint == null) return
        scope.launch {
            loading = true
            errorMsg = null
            val devJob = async { algoClient.fetchMonitorAbnormal("deviation", 40) }
            val allJob = async { algoClient.fetchMonitorAbnormal("all", 40) }
            val rdJob = async { algoClient.fetchMonitorRadar(false) }
            devJob.await().onSuccess { deviationList = it }.onFailure { errorMsg = it.message }
            allJob.await().onSuccess { allAbnormalList = it }
            rdJob.await().onSuccess { radarList = it }
            loading = false
        }
    }

    LaunchedEffect(endpoint) { reload() }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        // Sub-mode switcher + Single-Stock Abnormal Calculator bar
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .padding(horizontal = 14.dp, vertical = 9.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                FilterToggleChip("偏离红线 (${deviationList.size})", subMode == 0) { subMode = 0 }
                FilterToggleChip("全市场异动 (${allAbnormalList.size})", subMode == 1) { subMode = 1 }
                FilterToggleChip("雷达 (${radarList.size})", subMode == 2) { subMode = 2 }
                Spacer(Modifier.weight(1f))
                Icon(
                    Icons.Outlined.Refresh,
                    contentDescription = "刷新",
                    tint = c.textSecondary,
                    modifier = Modifier.size(19.dp).clickable { reload() },
                )
            }

            if (subMode == 0) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(
                        modifier = Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(9.dp))
                            .background(c.surfaceMuted)
                            .border(0.5.dp, c.border, RoundedCornerShape(9.dp))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Icon(Icons.Outlined.Calculate, contentDescription = null, tint = c.textMuted, modifier = Modifier.size(16.dp))
                        Box(modifier = Modifier.weight(1f)) {
                            if (calcSymbol.isEmpty()) {
                                Text("单票异动计算器（如 002912.SZ）", fontSize = 12.sp, color = c.textMuted)
                            }
                            BasicTextField(
                                value = calcSymbol,
                                onValueChange = { calcSymbol = it },
                                singleLine = true,
                                textStyle = TextStyle(fontSize = 13.sp, color = c.textPrimary, fontFeatureSettings = "tnum"),
                                cursorBrush = SolidColor(c.brand),
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(9.dp))
                            .background(c.brand)
                            .clickable(enabled = !calcBusy && calcSymbol.isNotBlank()) {
                                scope.launch {
                                    calcBusy = true
                                    errorMsg = null
                                    algoClient.calcMonitorAbnormal(calcSymbol)
                                        .onSuccess { calcResult = it }
                                        .onFailure { errorMsg = it.message }
                                    calcBusy = false
                                }
                            }
                            .padding(horizontal = 12.dp, vertical = 8.dp),
                    ) {
                        Text(if (calcBusy) "计算中" else "算触发价", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = Color.White)
                    }
                }
            }
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            if (!errorMsg.isNullOrBlank()) {
                item { Text(errorMsg!!, fontSize = 12.sp, color = c.up) }
            }

            // Calculator Result Card
            if (subMode == 0 && calcResult != null) {
                val res = calcResult!!
                item {
                    FinanceCard(onClick = { onSelectStock(res.symbol, res.name) }) {
                        Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Text("${res.name} (${res.symbol})", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                    TagBadge(abnormalLevelLabel(res.level), abnormalLevelBg(res.level), abnormalLevelColor(res.level))
                                }
                                Text("基准 ${res.benchmarkLabel}", fontSize = 11.sp, color = c.textMuted)
                            }
                            res.windows.forEach { w ->
                                Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                        Text("${w.label}：${"%+.2f%%".format(w.dev)} / ±${"%.0f%%".format(w.threshold)}", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary, style = TextStyle(fontFeatureSettings = "tnum"))
                                        val trig = if (w.triggerPrice > 0) "触发价 ${"%.2f".format(w.triggerPrice)}" else "余 ${"%.1f%%".format(w.remaining)}"
                                        Text(trig, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = if (w.progress >= 1.0) c.up else c.brand, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                    Box(modifier = Modifier.fillMaxWidth().height(5.dp).clip(RoundedCornerShape(3.dp)).background(c.surfaceMuted)) {
                                        Box(
                                            modifier = Modifier
                                                .fillMaxWidth(w.progress.toFloat().coerceIn(0.03f, 1f))
                                                .height(5.dp)
                                                .background(if (w.progress >= 1.0) c.up else if (w.progress >= 0.7) c.accentAmber else c.brand),
                                        )
                                    }
                                }
                            }
                            if (res.lastTriggerDate.isNotBlank()) {
                                Text("近30日最近越线：${res.lastTriggerDate}", fontSize = 11.sp, color = c.accentAmber)
                            }
                        }
                    }
                }
            }

            if (subMode == 0 || subMode == 1) {
                val activeList = if (subMode == 0) deviationList else allAbnormalList
                if (loading && activeList.isEmpty()) {
                    item {
                        Box(modifier = Modifier.fillMaxWidth().padding(28.dp), contentAlignment = Alignment.Center) {
                            CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
                        }
                    }
                } else if (activeList.isEmpty()) {
                    item {
                        EmptyStateBox(
                            title = if (subMode == 0) "暂无触发或临近偏离红线标的" else "暂无盘中异动标的",
                            subtitle = "上方单票计算器可随时查询任意 A 股 3/10/30 日偏离值与严重异动触发价",
                        )
                    }
                } else {
                    items(activeList, key = { "$subMode-${it.symbol}" }) { row ->
                        FinanceCard(onClick = { onSelectStock(row.symbol, row.name) }) {
                            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Row(horizontalArrangement = Arrangement.spacedBy(5.dp), verticalAlignment = Alignment.CenterVertically) {
                                            Text(row.name, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                            if (row.severe) TagBadge("严重异动", c.upSoft, c.up)
                                            if (row.level.isNotBlank()) {
                                                TagBadge(abnormalLevelLabel(row.level), abnormalLevelBg(row.level), abnormalLevelColor(row.level))
                                            }
                                        }
                                        val hasDev = row.dev3 != 0.0 || row.dev10 != 0.0 || row.dev30 != 0.0
                                        val subLine = if (hasDev) {
                                            "${row.symbol} · 3日${"%+.1f".format(row.dev3)}% · 10日${"%+.1f".format(row.dev10)}% · 30日${"%+.1f".format(row.dev30)}%"
                                        } else {
                                            buildString {
                                                append(row.symbol)
                                                if (row.turnoverRate > 0) append(" · 换手 ${"%.1f".format(row.turnoverRate)}%")
                                                if (row.volumeRatio > 0) append(" · 量比 ${"%.1f".format(row.volumeRatio)}")
                                            }
                                        }
                                        Text(subLine, fontSize = 11.sp, color = c.textSecondary, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                    ChangePill(row.changePercent)
                                }
                                if (row.triggerPrice > 0) {
                                    Text(
                                        text = "距${row.worstKey}红线剩余 ${"%.2f%%".format(row.remaining)} · 估算触发价 ${"%.2f".format(row.triggerPrice)}",
                                        fontSize = 11.sp,
                                        color = if (row.remaining <= 0) c.up else c.accentAmber,
                                        style = TextStyle(fontFeatureSettings = "tnum"),
                                    )
                                }
                            }
                        }
                    }
                }
            } else {
                // Live Full-Market Radar
                if (radarList.isEmpty()) {
                    item {
                        EmptyStateBox(
                            title = "暂无盘中雷达信号",
                            subtitle = "交易时段内扫描全市场急速拉升、放量突破与急跌异动信号",
                            actionLabel = "立即扫描一次",
                            onAction = {
                                scope.launch {
                                    algoClient.fetchMonitorRadar(force = true).onSuccess { radarList = it }
                                }
                            },
                        )
                    }
                } else {
                    items(radarList.take(40), key = { "${it.symbol}-${it.triggeredAt}-${it.signalLabel}" }) { sig ->
                        FinanceCard(onClick = { onSelectStock(sig.symbol, sig.name) }) {
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Icon(Icons.Outlined.Radar, contentDescription = null, tint = c.brand, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(8.dp))
                                Column(modifier = Modifier.weight(1f)) {
                                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                        Text(sig.name, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                        if (sig.signalLabel.isNotBlank()) TagBadge(sig.signalLabel, c.brandSoft, c.brand)
                                    }
                                    if (sig.detail.isNotBlank()) {
                                        Text(sig.detail, fontSize = 11.sp, color = c.textSecondary, maxLines = 2)
                                    }
                                }
                                ChangePill(sig.changePercent)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun FilterToggleChip(label: String, active: Boolean, onClick: () -> Unit) {
    val c = LocalEasyStockColors.current
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(7.dp))
            .background(if (active) c.brandSoft else c.surfaceMuted)
            .border(0.5.dp, if (active) c.brand else c.border, RoundedCornerShape(7.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 9.dp, vertical = 5.dp),
    ) {
        Text(
            text = label,
            fontSize = 11.sp,
            fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
            color = if (active) c.brand else c.textSecondary,
        )
    }
}

@Composable
internal fun abnormalLevelColor(level: String): Color {
    val c = LocalEasyStockColors.current
    return when (level) {
        "triggered" -> c.up
        "near" -> c.accentAmber
        "watch" -> c.brand
        else -> c.textMuted
    }
}

@Composable
internal fun abnormalLevelBg(level: String): Color {
    val c = LocalEasyStockColors.current
    return when (level) {
        "triggered" -> c.upSoft
        "near" -> c.accentAmberSoft
        "watch" -> c.brandSoft
        else -> c.surfaceMuted
    }
}

internal fun abnormalLevelLabel(level: String): String = when (level) {
    "triggered" -> "已越红线"
    "near" -> "临近触发"
    "watch" -> "观察区间"
    else -> "正常"
}
