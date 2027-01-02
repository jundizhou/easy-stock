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
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.NotificationsActive
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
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
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.easystock.android.ui.components.ChangePill
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.MarketBreadthBar
import org.easystock.android.ui.components.SectionHeader
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.components.formatAmountCN
import org.easystock.android.ui.components.formatShortTime
import org.easystock.android.ui.components.priceToneColor
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.BackendEndpoint
import org.easystock.core.backend.CockpitBriefItem
import org.easystock.core.backend.CockpitFactsSnapshot
import org.easystock.core.backend.CockpitStatusSnapshot
import org.easystock.core.backend.ConnectionMode
import org.easystock.core.backend.LimitUpLadderOverview
import org.easystock.core.backend.MarketIndexQuote
import org.easystock.core.backend.MarketNewsItem
import org.easystock.core.backend.WatchlistRow

@Composable
fun CockpitScreen(
    endpoint: BackendEndpoint?,
    startupError: String?,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
    monitorRunning: Boolean,
    onToggleMonitor: (Boolean) -> Unit,
    onOpenSearch: () -> Unit,
    onOpenMarketSubTab: (subTab: Int) -> Unit,
    onOpenReviews: () -> Unit,
    onOpenAI: (String) -> Unit,
    onOpenSettings: () -> Unit,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var indexes by remember { mutableStateOf<List<MarketIndexQuote>>(emptyList()) }
    var watchlist by remember { mutableStateOf<List<WatchlistRow>>(emptyList()) }
    var ladder by remember { mutableStateOf<LimitUpLadderOverview?>(null) }
    var news by remember { mutableStateOf<List<MarketNewsItem>>(emptyList()) }
    var cockpitFacts by remember { mutableStateOf<CockpitFactsSnapshot?>(null) }
    var cockpitStatus by remember { mutableStateOf<CockpitStatusSnapshot?>(null) }
    var latestBrief by remember { mutableStateOf<CockpitBriefItem?>(null) }
    var briefExpanded by remember { mutableStateOf(false) }
    var patrolNotice by remember { mutableStateOf<String?>(null) }
    var expandedNewsId by remember { mutableStateOf<String?>(null) }
    var loading by remember { mutableStateOf(false) }

    fun reload() {
        if (endpoint == null) return
        scope.launch {
            loading = true
            val idxJob = async { apiClient.fetchMarketIndexes() }
            val watchJob = async { apiClient.fetchMonitorWatchlist() }
            val newsJob = async { apiClient.fetchMarketNews(15) }
            val ladderJob = async { apiClient.fetchLimitUpOverview() }
            val factsJob = async { algoClient.fetchCockpitFacts() }
            val statusJob = async { algoClient.fetchCockpitStatus() }
            val briefsJob = async { algoClient.fetchCockpitBriefs(3) }
            idxJob.await().onSuccess { indexes = it }
            watchJob.await().onSuccess { watchlist = it }
            newsJob.await().onSuccess { news = it }
            ladderJob.await().onSuccess { ladder = it }
            factsJob.await().onSuccess { cockpitFacts = it }
            statusJob.await().onSuccess { cockpitStatus = it }
            briefsJob.await().onSuccess { list -> latestBrief = list.firstOrNull() }
            loading = false
        }
    }

    LaunchedEffect(endpoint) { reload() }

    // Poll while an AI patrol brief is actively running
    LaunchedEffect(latestBrief?.id, latestBrief?.status, latestBrief?.narrativeStatus) {
        val b = latestBrief ?: return@LaunchedEffect
        if (b.status == "running" || b.narrativeStatus == "running") {
            delay(3_000)
            algoClient.fetchCockpitBriefs(3).onSuccess { list ->
                latestBrief = list.firstOrNull()
            }
        }
    }

    LazyColumn(
        modifier = Modifier
            .fillMaxSize()
            .background(c.canvas),
        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 10.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        // 1. Sleek search bar + live runtime status pill
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(10.dp))
                        .background(c.surface)
                        .clickable(onClick = onOpenSearch)
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(Icons.Outlined.Search, contentDescription = null, tint = c.textMuted, modifier = Modifier.size(18.dp))
                    Text(
                        text = "搜索 A股 / 港股 / ETF 量化与 AI 研究",
                        fontSize = 13.sp,
                        color = c.textMuted,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Box(
                    modifier = Modifier
                        .clip(RoundedCornerShape(10.dp))
                        .background(if (endpoint != null) c.accentJadeSoft else c.accentAmberSoft)
                        .clickable(onClick = onOpenSettings)
                        .padding(horizontal = 10.dp, vertical = 10.dp),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                        Box(
                            modifier = Modifier
                                .size(7.dp)
                                .clip(CircleShape)
                                .background(if (endpoint != null) c.accentJade else c.accentAmber),
                        )
                        Text(
                            text = when {
                                startupError != null -> "未就绪"
                                endpoint == null -> "启动中"
                                endpoint.mode == ConnectionMode.DESKTOP_COMPANION -> "伴侣"
                                else -> "Eino"
                            },
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = if (endpoint != null) c.accentJade else c.accentAmber,
                        )
                    }
                }
                IconButton(
                    onClick = { reload() },
                    enabled = !loading && endpoint != null,
                    modifier = Modifier.size(36.dp),
                ) {
                    Icon(Icons.Outlined.Refresh, contentDescription = "刷新", tint = c.textSecondary, modifier = Modifier.size(20.dp))
                }
            }
        }

        if (startupError != null) {
            item {
                FinanceCard(onClick = onOpenSettings) {
                    Text(startupError, fontSize = 12.sp, color = c.up, modifier = Modifier.padding(12.dp))
                }
            }
        }

        // 2. Core Market Indexes Strip
        if (indexes.isNotEmpty()) {
            item {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(indexes.take(8), key = { it.symbol.ifBlank { it.name } }) { idx ->
                        val tone = priceToneColor(idx.changePercent)
                        val softWash = when {
                            idx.changePercent > 0 -> c.upSoft
                            idx.changePercent < 0 -> c.downSoft
                            else -> c.surfaceMuted
                        }
                        FinanceCard(
                            modifier = Modifier.width(120.dp),
                            cornerRadius = 10.dp,
                            onClick = { if (idx.symbol.isNotBlank()) onSelectStock(idx.symbol, idx.name) },
                        ) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .background(softWash.copy(alpha = 0.45f))
                                    .padding(horizontal = 10.dp, vertical = 9.dp),
                            ) {
                                Text(idx.name, fontSize = 12.sp, fontWeight = FontWeight.Medium, color = c.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Spacer(Modifier.height(4.dp))
                                Text("%.2f".format(idx.price), fontSize = 16.sp, fontWeight = FontWeight.Bold, color = tone, style = TextStyle(fontFeatureSettings = "tnum"))
                                Spacer(Modifier.height(2.dp))
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                    Text("%+.2f%%".format(idx.changePercent), fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = tone, style = TextStyle(fontFeatureSettings = "tnum"))
                                    if (idx.amount > 0) {
                                        Text(formatAmountCN(idx.amount), fontSize = 10.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // 3. Quantitative Algorithm & AI Tool Launchpad (Direct 1-Tap Access!)
        item {
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                AlgoShortcutTile("AI主线", "情绪周期", c.accentAmber, Modifier.weight(1f)) { onOpenMarketSubTab(1) }
                AlgoShortcutTile("联动共振", "四维扫描", c.brand, Modifier.weight(1f)) { onOpenMarketSubTab(2) }
                AlgoShortcutTile("异动计算", "红线触发价", c.up, Modifier.weight(1f)) { onOpenMarketSubTab(3) }
                AlgoShortcutTile("龙虎资金", "热股与ETF", c.accentJade, Modifier.weight(1f)) { onOpenMarketSubTab(6) }
            }
        }

        // 4. AI Cockpit Patrol Brief + Local Market Temperature (`local-breadth-v1`)
        item {
            FinanceCard {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Icon(Icons.Outlined.AutoAwesome, contentDescription = null, tint = c.brand, modifier = Modifier.size(16.dp))
                            Text("总控台 AI 巡查简报", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                            cockpitFacts?.temperature?.let { t ->
                                TagBadge(
                                    text = "全A温度 ${"%.0f".format(t.value)}°",
                                    backgroundColor = if (t.value >= 55) c.upSoft else c.downSoft,
                                    contentColor = if (t.value >= 55) c.up else c.down,
                                )
                            }
                        }
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(7.dp))
                                .background(c.brandSoft)
                                .clickable {
                                    scope.launch {
                                        val phase = cockpitStatus?.phase?.takeIf { it in setOf("pre_open", "intraday", "post_close") } ?: "intraday"
                                        patrolNotice = "正在采集全市场事实并启动 AI 巡查…"
                                        algoClient.triggerCockpitBrief(phase)
                                            .onSuccess { b ->
                                                latestBrief = b
                                                patrolNotice = null
                                            }
                                            .onFailure { patrolNotice = it.message }
                                    }
                                }
                                .padding(horizontal = 9.dp, vertical = 5.dp),
                        ) {
                            Text("立即巡查", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = c.brand)
                        }
                    }

                    cockpitFacts?.temperature?.let { t ->
                        MarketBreadthBar(
                            leftValue = t.up,
                            rightValue = t.down,
                            leftLabel = "上涨 ${t.up}家 (${"%.0f%%".format(t.upPercent)})",
                            rightLabel = "下跌 ${t.down}家 · 中位数 ${"%+.2f%%".format(t.medianChangePercent)}",
                        )
                    }

                    patrolNotice?.let { msg ->
                        Text(msg, fontSize = 12.sp, color = c.brand)
                    }

                    val brief = latestBrief
                    if (brief != null) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(c.surfaceMuted)
                                .clickable { briefExpanded = !briefExpanded }
                                .padding(10.dp),
                            verticalArrangement = Arrangement.spacedBy(5.dp),
                        ) {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text(
                                    text = "${brief.label.ifBlank { brief.phase }} · ${brief.sessionDate}",
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = c.brand,
                                )
                                Text(
                                    text = if (brief.status == "running" || brief.narrativeStatus == "running") "AI 撰写中…" else if (briefExpanded) "收起" else "展开全文",
                                    fontSize = 11.sp,
                                    color = c.textMuted,
                                )
                            }
                            val text = brief.narrative.ifBlank { brief.error.ifBlank { "事实快照已采集，等待大模型生成巡查叙述" } }
                            Text(
                                text = text,
                                fontSize = 12.5.sp,
                                lineHeight = 19.sp,
                                color = c.textPrimary,
                                maxLines = if (briefExpanded) 40 else 4,
                                overflow = TextOverflow.Ellipsis,
                            )
                            if (brief.unverifiedNumbers.isNotEmpty()) {
                                Text(
                                    text = "核对提醒：请复核 ${brief.unverifiedNumbers.take(4).joinToString("、")}",
                                    fontSize = 10.sp,
                                    color = c.accentAmber,
                                )
                            }
                        }
                    } else {
                        Text(
                            text = "一键自动采集全A涨跌温度、三维情绪、板块资金与连板生态，生成带数值核验的 AI 盘面简报。",
                            fontSize = 12.sp,
                            color = c.textMuted,
                            lineHeight = 17.sp,
                        )
                    }
                }
            }
        }

        // 5. Short-Term Market Temperature & Limit-Up Ecology Card
        ladder?.let { ov ->
            item {
                FinanceCard(onClick = { onOpenMarketSubTab(1) }) {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(
                            title = "短线情绪与涨停生态",
                            subtitle = ov.tradeDate,
                            actionLabel = "情绪周期与连板 >",
                            onAction = { onOpenMarketSubTab(1) },
                        )
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            PulseStat("涨停家数", "${ov.limitUpCount}", c.up)
                            PulseStat("连板家数", "${ov.boardCount}", c.up)
                            PulseStat("最高高度", "${ov.maxStreak}板", c.accentAmber)
                            PulseStat("炸板家数", "${ov.reopenedCount}", c.down)
                        }
                        MarketBreadthBar(
                            leftValue = ov.limitUpCount,
                            rightValue = ov.reopenedCount,
                            leftLabel = "封板 ${ov.limitUpCount}家",
                            rightLabel = "炸板 ${ov.reopenedCount}家",
                        )
                        if (ov.hotConcepts.isNotEmpty()) {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                items(ov.hotConcepts) { concept ->
                                    TagBadge("# $concept", c.brandSoft, c.brand)
                                }
                            }
                        }
                    }
                }
            }
        }

        // 6. Compact Live Monitor Switch + Quick Actions
        item {
            FinanceCard {
                Column {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Icon(
                                Icons.Outlined.NotificationsActive,
                                contentDescription = null,
                                tint = if (monitorRunning) c.brand else c.textMuted,
                                modifier = Modifier.size(18.dp),
                            )
                            Column {
                                Text("盘中实时盯盘提醒", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                Text(
                                    if (monitorRunning) "前台监控运行中 · 异动/止盈止损即时推送" else "开启后交易时段后台监控自选异动",
                                    fontSize = 11.sp,
                                    color = c.textMuted,
                                )
                            }
                        }
                        Switch(
                            checked = monitorRunning,
                            onCheckedChange = onToggleMonitor,
                            modifier = Modifier.scale(0.84f),
                            colors = SwitchDefaults.colors(
                                checkedThumbColor = Color.White,
                                checkedTrackColor = c.brand,
                                uncheckedThumbColor = c.textMuted,
                                uncheckedTrackColor = c.surfaceMuted,
                                uncheckedBorderColor = c.border,
                            ),
                        )
                    }
                    HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                    Row(modifier = Modifier.fillMaxWidth()) {
                        QuickEntryCell("AI 盘面速评", c.brand, Modifier.weight(1f)) {
                            onOpenAI("请结合今日核心指数、全A温度、涨停连板高度与主线题材，给出清晰的盘面结构判断与明日观察重点。")
                        }
                        Box(modifier = Modifier.width(0.5.dp).height(40.dp).background(c.divider))
                        QuickEntryCell("大V 每日共识", c.accentJade, Modifier.weight(1f), onOpenReviews)
                        Box(modifier = Modifier.width(0.5.dp).height(40.dp).background(c.divider))
                        QuickEntryCell("行业主力资金", c.up, Modifier.weight(1f)) { onOpenMarketSubTab(5) }
                    }
                }
            }
        }

        // 7. Watchlist Mini Strip
        if (watchlist.isNotEmpty()) {
            item {
                FinanceCard {
                    Column {
                        Box(modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp)) {
                            SectionHeader(title = "自选盯盘", subtitle = "${watchlist.size}只")
                        }
                        watchlist.take(5).forEachIndexed { idx, row ->
                            if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onSelectStock(row.symbol, row.name) }
                                    .padding(horizontal = 14.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(row.name.ifBlank { row.symbol }, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                    Text(row.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                }
                                Text(
                                    text = if (row.price > 0) "%.2f".format(row.price) else "--",
                                    fontSize = 14.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = priceToneColor(row.changePercent),
                                    style = TextStyle(fontFeatureSettings = "tnum"),
                                    modifier = Modifier.padding(end = 12.dp),
                                )
                                ChangePill(row.changePercent)
                            }
                        }
                    }
                }
            }
        }

        // 8. Live CLS Telegraph News Feed
        if (news.isNotEmpty()) {
            item { SectionHeader(title = "财联社快讯", subtitle = "实时电报") }
            item {
                FinanceCard {
                    Column {
                        news.take(12).forEachIndexed { idx, item ->
                            if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            val expanded = expandedNewsId == item.id
                            val isImportant = item.tags.any { it.contains("重要") || it.contains("加红") }
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { expandedNewsId = if (expanded) null else item.id }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp),
                            ) {
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    Spacer(Modifier.height(5.dp))
                                    Box(modifier = Modifier.size(6.dp).clip(CircleShape).background(if (isImportant) c.up else c.brand))
                                }
                                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Text(formatShortTime(item.publishedAt).ifBlank { "刚刚" }, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                        if (item.tags.isNotEmpty()) {
                                            TagBadge(item.tags.first(), if (isImportant) c.upSoft else c.surfaceMuted, if (isImportant) c.up else c.textSecondary)
                                        }
                                    }
                                    Text(
                                        text = item.title.ifBlank { item.content },
                                        fontSize = 13.sp,
                                        lineHeight = 19.sp,
                                        fontWeight = if (isImportant) FontWeight.SemiBold else FontWeight.Normal,
                                        color = if (isImportant) c.up else c.textPrimary,
                                        maxLines = if (expanded) 12 else 2,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    if (expanded && item.content.isNotBlank() && item.content != item.title) {
                                        Text(item.content, fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun AlgoShortcutTile(
    title: String,
    subtitle: String,
    accent: Color,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    val c = LocalEasyStockColors.current
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(10.dp))
            .background(c.surface)
            .border(0.5.dp, c.border, RoundedCornerShape(10.dp))
            .clickable(onClick = onClick)
            .padding(vertical = 9.dp, horizontal = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        Text(title, fontSize = 12.sp, fontWeight = FontWeight.Bold, color = accent, maxLines = 1)
        Text(subtitle, fontSize = 10.sp, color = c.textMuted, maxLines = 1)
    }
}

@Composable
private fun PulseStat(label: String, value: String, valueColor: Color) {
    val c = LocalEasyStockColors.current
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Box(modifier = Modifier.height(26.dp), contentAlignment = Alignment.BottomCenter) {
            Text(
                text = value,
                fontSize = 18.sp,
                lineHeight = 22.sp,
                fontWeight = FontWeight.Bold,
                color = valueColor,
                style = TextStyle(fontFeatureSettings = "tnum"),
            )
        }
        Spacer(Modifier.height(2.dp))
        Text(text = label, fontSize = 11.sp, color = c.textSecondary)
    }
}

@Composable
private fun QuickEntryCell(label: String, accent: Color, modifier: Modifier = Modifier, onClick: () -> Unit) {
    Box(
        modifier = modifier.clickable(onClick = onClick).padding(vertical = 11.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(label, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = accent)
    }
}
