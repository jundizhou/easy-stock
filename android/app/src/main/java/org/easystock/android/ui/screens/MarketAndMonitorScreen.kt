package org.easystock.android.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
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
import org.easystock.android.ui.components.UnderlineTabBar
import org.easystock.android.ui.components.formatAmountCN
import org.easystock.android.ui.components.priceToneColor
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.BackendEndpoint
import org.easystock.core.backend.BillboardRow
import org.easystock.core.backend.EmotionHistorySnapshot
import org.easystock.core.backend.FuturesConsensusRow
import org.easystock.core.backend.HotStockRankItem
import org.easystock.core.backend.LadderMainlineAIView
import org.easystock.core.backend.LimitUpLadderOverview
import org.easystock.core.backend.NationalTeamEtfRow
import org.easystock.core.backend.SectorFlowRow
import org.easystock.core.backend.ThemeSummaryRow
import org.easystock.core.backend.WatchlistRow

@Composable
fun MarketAndMonitorScreen(
    endpoint: BackendEndpoint?,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
    initialSubTab: Int = 1,
    resonanceInitialSymbol: String = "000300.SH",
    onOpenSearch: () -> Unit,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()
    val subTabs = listOf("自选", "连板梯队", "联动共振", "异动监控", "趋势题材", "行业资金", "龙虎与情绪")
    var selectedSubTab by remember(initialSubTab) { mutableIntStateOf(initialSubTab.coerceIn(0, subTabs.lastIndex)) }

    var watchlist by remember { mutableStateOf<List<WatchlistRow>>(emptyList()) }
    var ladder by remember { mutableStateOf<LimitUpLadderOverview?>(null) }
    var emotionHistory by remember { mutableStateOf<EmotionHistorySnapshot?>(null) }
    var mainlineAI by remember { mutableStateOf<LadderMainlineAIView?>(null) }
    var mainlineBusy by remember { mutableStateOf(false) }
    var mainlineNotice by remember { mutableStateOf<String?>(null) }
    var themes by remember { mutableStateOf<List<ThemeSummaryRow>>(emptyList()) }
    var sectorFlows by remember { mutableStateOf<List<SectorFlowRow>>(emptyList()) }
    var billboard by remember { mutableStateOf<List<BillboardRow>>(emptyList()) }
    var hotRanks by remember { mutableStateOf<List<HotStockRankItem>>(emptyList()) }
    var futuresConsensus by remember { mutableStateOf<List<FuturesConsensusRow>>(emptyList()) }
    var nationalEtfs by remember { mutableStateOf<List<NationalTeamEtfRow>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }
    var errorText by remember { mutableStateOf<String?>(null) }

    fun loadTab(tab: Int) {
        if (endpoint == null) return
        scope.launch {
            loading = true
            errorText = null
            when (tab) {
                0 -> apiClient.fetchMonitorWatchlist().onSuccess { watchlist = it }.onFailure { errorText = it.message }
                1 -> {
                    val ladJob = async { apiClient.fetchLimitUpOverview() }
                    val emoJob = async { algoClient.fetchEmotionHistory() }
                    val aiJob = async { algoClient.fetchLadderMainlineAI() }
                    ladJob.await().onSuccess { ladder = it }.onFailure { errorText = it.message }
                    emoJob.await().onSuccess { emotionHistory = it }
                    aiJob.await().onSuccess { mainlineAI = it }
                }
                4 -> apiClient.fetchThemesOverview().onSuccess { themes = it }.onFailure { errorText = it.message }
                5 -> apiClient.fetchSectorFlows("industry").onSuccess { sectorFlows = it }.onFailure { errorText = it.message }
                6 -> {
                    val bbJob = async { apiClient.fetchBillboard() }
                    val hotJob = async { algoClient.fetchHotStockRanks() }
                    val futJob = async { algoClient.fetchFuturesConsensus() }
                    val etfJob = async { algoClient.fetchNationalTeamEtfs() }
                    bbJob.await().onSuccess { billboard = it }.onFailure { errorText = it.message }
                    hotJob.await().onSuccess { hotRanks = it }
                    futJob.await().onSuccess { futuresConsensus = it }
                    etfJob.await().onSuccess { nationalEtfs = it }
                }
            }
            loading = false
        }
    }

    LaunchedEffect(endpoint, selectedSubTab) {
        if (selectedSubTab !in setOf(2, 3)) loadTab(selectedSubTab)
    }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        UnderlineTabBar(
            tabs = subTabs,
            selectedIndex = selectedSubTab,
            onSelect = { selectedSubTab = it },
        )

        // Dedicated Algorithmic Engines (Tabs 2, 3)
        when (selectedSubTab) {
            2 -> {
                ResonanceScanView(
                    endpoint = endpoint,
                    algoClient = algoClient,
                    initialSymbol = resonanceInitialSymbol,
                    onSelectStock = onSelectStock,
                )
                return
            }
            3 -> {
                AbnormalMonitorView(
                    endpoint = endpoint,
                    algoClient = algoClient,
                    onSelectStock = onSelectStock,
                )
                return
            }
        }

        if (loading && isTabEmpty(selectedSubTab, watchlist, ladder, themes, sectorFlows, billboard)) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
                    Text("加载实时行情…", fontSize = 12.sp, color = c.textMuted)
                }
            }
            return
        }

        if (errorText != null) {
            Text("加载提示：$errorText", fontSize = 12.sp, color = c.up, modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp))
        }

        when (selectedSubTab) {
            // 0: 自选
            0 -> {
                if (watchlist.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                        EmptyStateBox(
                            title = "尚未添加自选股",
                            subtitle = "搜索任意 A股 / 港股 / ETF 即可加入自选并开启盘中异动提醒",
                            actionLabel = "添加自选标的",
                            onAction = onOpenSearch,
                        )
                    }
                } else {
                    TableHeaderRow("标的 / 代码", "最新价", "涨跌幅")
                    LazyColumn(modifier = Modifier.fillMaxSize().background(c.surface)) {
                        itemsIndexed(watchlist, key = { _, it -> it.symbol }) { idx, row ->
                            if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { onSelectStock(row.symbol, row.name) }
                                    .padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(row.name.ifBlank { row.symbol }, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                    Text(row.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                }
                                Text(
                                    text = if (row.price > 0) "%.2f".format(row.price) else "--",
                                    fontSize = 15.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    color = priceToneColor(row.changePercent),
                                    style = TextStyle(fontFeatureSettings = "tnum"),
                                    modifier = Modifier.padding(end = 14.dp),
                                )
                                ChangePill(row.changePercent)
                            }
                        }
                    }
                }
            }

            // 1: 连板梯队 + 情绪周期曲线 + AI 主线研判
            1 -> {
                val ov = ladder
                if (ov == null || ov.stocks.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                        EmptyStateBox(title = "暂无连板数据", subtitle = "非交易时段或上游同步中，可稍后重新加载", actionLabel = "重新加载", onAction = { loadTab(1) })
                    }
                } else {
                    val grouped = remember(ov.stocks) {
                        ov.stocks.groupBy { it.streak }.entries.sortedByDescending { it.key }
                    }
                    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = 16.dp)) {
                        item {
                            Row(
                                modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 14.dp, vertical = 10.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                            ) {
                                MiniMetric("涨停", "${ov.limitUpCount}家", c.up)
                                MiniMetric("连板", "${ov.boardCount}家", c.up)
                                MiniMetric("高度", "${ov.maxStreak}连板", c.accentAmber)
                                MiniMetric("炸板", "${ov.reopenedCount}家", c.down)
                            }
                            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                        }

                        // Supercharged Emotion Cycle Curve + AI Mainline Synthesis
                        item {
                            EmotionCycleAndMainlineCard(
                                emotionHistory = emotionHistory,
                                mainlineAI = mainlineAI,
                                mainlineBusy = mainlineBusy,
                                mainlineNotice = mainlineNotice,
                                onTriggerMainlineAI = {
                                    scope.launch {
                                        mainlineBusy = true
                                        mainlineNotice = "正在调用 Eino 研判当日连板主线与角色分工…"
                                        algoClient.triggerLadderMainlineAI(tradeDate = ov.tradeDate, force = true)
                                            .onSuccess { res ->
                                                mainlineAI = res
                                                mainlineNotice = if (res?.status == "running") "主线 AI 研判进行中，请稍候刷新" else null
                                            }
                                            .onFailure { mainlineNotice = "研判失败：${it.message}" }
                                        mainlineBusy = false
                                    }
                                },
                                onSelectStock = onSelectStock,
                            )
                        }

                        grouped.forEach { (streak, stocks) ->
                            item(key = "header-$streak") {
                                Row(
                                    modifier = Modifier.fillMaxWidth().background(c.canvas).padding(horizontal = 14.dp, vertical = 7.dp),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Text(
                                        text = if (streak <= 1) "首板涨停" else "${streak}连板梯队",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.Bold,
                                        color = if (streak >= 3) c.up else c.textSecondary,
                                    )
                                    Text("${stocks.size}家", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                }
                            }
                            itemsIndexed(stocks, key = { _, st -> "${streak}-${st.symbol}" }) { idx, st ->
                                Column(modifier = Modifier.fillMaxWidth().background(c.surface)) {
                                    if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clickable { onSelectStock(st.symbol, st.name) }
                                            .padding(horizontal = 14.dp, vertical = 10.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                                Text(st.name, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                                if (st.theme.isNotBlank()) TagBadge(st.theme, c.upSoft, c.up)
                                            }
                                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                Text(st.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                                if (st.limitTime.isNotBlank()) Text("封 ${st.limitTime}", fontSize = 11.sp, color = c.textSecondary, style = TextStyle(fontFeatureSettings = "tnum"))
                                                if (st.amount > 0) Text("额 ${formatAmountCN(st.amount)}", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                            }
                                        }
                                        if (st.price > 0) {
                                            Text("%.2f".format(st.price), fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.up, style = TextStyle(fontFeatureSettings = "tnum"), modifier = Modifier.padding(end = 10.dp))
                                        }
                                        ChangePill(st.changePercent)
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 4: 趋势题材
            4 -> {
                LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(themes, key = { it.id }) { theme ->
                        val ratio = if (theme.matchedNodes > 0) theme.risingNodes.toFloat() / theme.matchedNodes else 0f
                        FinanceCard {
                            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(theme.name, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                        if (theme.matchedNodes > 0) {
                                            Text("上涨广度 ${theme.risingNodes}/${theme.matchedNodes} (${(ratio * 100).toInt()}%)", fontSize = 11.sp, color = c.textSecondary, style = TextStyle(fontFeatureSettings = "tnum"))
                                        }
                                    }
                                    ChangePill(theme.changePercent)
                                }
                                if (theme.leaders.isNotEmpty()) {
                                    LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        items(theme.leaders.take(5)) { leader -> TagBadge(leader, c.surfaceMuted, c.textPrimary) }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 5: 行业主力资金
            5 -> {
                if (sectorFlows.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                        EmptyStateBox(title = "暂无行业资金流数据", subtitle = "可稍后点击重试", actionLabel = "重试", onAction = { loadTab(5) })
                    }
                } else {
                    TableHeaderRow("行业板块", "主力净流入", "涨跌幅")
                    LazyColumn(modifier = Modifier.fillMaxSize().background(c.surface)) {
                        itemsIndexed(sectorFlows, key = { _, it -> it.code.ifBlank { it.name } }) { idx, row ->
                            if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 11.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(row.name, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                    if (row.fiveDayMainNet != 0.0) {
                                        Text("5日 ${formatAmountCN(row.fiveDayMainNet)}", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                }
                                Column(horizontalAlignment = Alignment.End, modifier = Modifier.padding(end = 12.dp)) {
                                    Text(formatAmountCN(row.mainNetInflow), fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = priceToneColor(row.mainNetInflow), style = TextStyle(fontFeatureSettings = "tnum"))
                                    if (row.mainNetRatio != 0.0) {
                                        Text("占比 %+.1f%%".format(row.mainNetRatio), fontSize = 10.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                }
                                ChangePill(row.changePercent)
                            }
                        }
                    }
                }
            }

            // 6: 龙虎榜 + 人气热股 + 期货共识 + 国家队ETF
            else -> {
                LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (hotRanks.isNotEmpty()) {
                        item { SectionHeader(title = "人气热股榜", subtitle = "Top ${hotRanks.take(8).size}") }
                        item {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                items(hotRanks.take(10), key = { "${it.rank}-${it.symbol}" }) { item ->
                                    FinanceCard(
                                        modifier = Modifier.width(126.dp),
                                        cornerRadius = 10.dp,
                                        onClick = { onSelectStock(item.symbol, item.name) },
                                    ) {
                                        Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                            Row(horizontalArrangement = Arrangement.spacedBy(4.dp), verticalAlignment = Alignment.CenterVertically) {
                                                TagBadge("#${item.rank}", if (item.rank <= 3) c.upSoft else c.surfaceMuted, if (item.rank <= 3) c.up else c.textSecondary)
                                                Text(item.name, fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                            }
                                            Text(
                                                text = "%+.2f%%".format(item.changePercent),
                                                fontSize = 13.sp,
                                                fontWeight = FontWeight.Bold,
                                                color = priceToneColor(item.changePercent),
                                                style = TextStyle(fontFeatureSettings = "tnum"),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (futuresConsensus.isNotEmpty()) {
                        item { SectionHeader(title = "股指期货席位多空共识") }
                        item {
                            FinanceCard {
                                Column {
                                    futuresConsensus.take(6).forEachIndexed { idx, f ->
                                        if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                                        Row(modifier = Modifier.fillMaxWidth().padding(12.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(f.name, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                                if (f.summary.isNotBlank()) Text(f.summary, fontSize = 11.sp, color = c.textSecondary, maxLines = 2)
                                            }
                                            if (f.bias.isNotBlank()) {
                                                TagBadge(f.bias, c.brandSoft, c.brand)
                                            } else {
                                                Text(
                                                    text = "净变 ${"%+.0f".format(f.netChange)}手",
                                                    fontSize = 12.sp,
                                                    fontWeight = FontWeight.Bold,
                                                    color = priceToneColor(f.netChange),
                                                    style = TextStyle(fontFeatureSettings = "tnum"),
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }

                    if (nationalEtfs.isNotEmpty()) {
                        item { SectionHeader(title = "国家队宽基 ETF 申赎估算") }
                        item {
                            FinanceCard {
                                Column {
                                    nationalEtfs.take(6).forEachIndexed { idx, etf ->
                                        if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                                        Row(
                                            modifier = Modifier.fillMaxWidth().clickable { if (etf.symbol.isNotBlank()) onSelectStock(etf.symbol, etf.name) }.padding(12.dp),
                                            horizontalArrangement = Arrangement.SpaceBetween,
                                            verticalAlignment = Alignment.CenterVertically,
                                        ) {
                                            Column(modifier = Modifier.weight(1f)) {
                                                Text(etf.name, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                                Text(etf.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                            }
                                            Text(
                                                text = formatAmountCN(etf.netInflow),
                                                fontSize = 13.sp,
                                                fontWeight = FontWeight.Bold,
                                                color = priceToneColor(etf.netInflow),
                                                style = TextStyle(fontFeatureSettings = "tnum"),
                                            )
                                        }
                                    }
                                }
                            }
                        }
                    }

                    item { SectionHeader(title = "当日龙虎榜", subtitle = "${billboard.size}条") }
                    if (billboard.isEmpty()) {
                        item { EmptyStateBox(title = "暂无龙虎榜数据", subtitle = "收盘后更新当日龙虎榜席位与净额", actionLabel = "重试", onAction = { loadTab(6) }) }
                    } else {
                        items(billboard.take(30), key = { "${it.tradeDate}-${it.symbol}-${it.reason.hashCode()}" }) { row ->
                            FinanceCard(onClick = { onSelectStock(row.symbol, row.name) }) {
                                Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Text(row.name, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                            Text(row.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                            if (row.institutionBuyers > 0) TagBadge("机构买x${row.institutionBuyers}", c.brandSoft, c.brand)
                                        }
                                        ChangePill(row.changePercent)
                                    }
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                        Text(row.reason.ifBlank { row.tradeDate }, fontSize = 11.sp, color = c.textSecondary, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                                        Spacer(Modifier.width(8.dp))
                                        Text("净额 ${formatAmountCN(row.netAmount)}", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = priceToneColor(row.netAmount), style = TextStyle(fontFeatureSettings = "tnum"))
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
private fun TableHeaderRow(col1: String, col2: String, col3: String) {
    val c = LocalEasyStockColors.current
    Row(modifier = Modifier.fillMaxWidth().background(c.surfaceMuted).padding(horizontal = 14.dp, vertical = 7.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(col1, fontSize = 11.sp, color = c.textMuted, modifier = Modifier.weight(1f))
        Text(col2, fontSize = 11.sp, color = c.textMuted, modifier = Modifier.padding(end = 26.dp))
        Text(col3, fontSize = 11.sp, color = c.textMuted, modifier = Modifier.width(64.dp))
    }
    HorizontalDivider(thickness = 0.5.dp, color = c.divider)
}

@Composable
private fun MiniMetric(label: String, value: String, color: androidx.compose.ui.graphics.Color) {
    val c = LocalEasyStockColors.current
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(label, fontSize = 11.sp, color = c.textMuted)
        Text(value, fontSize = 13.sp, fontWeight = FontWeight.Bold, color = color, style = TextStyle(fontFeatureSettings = "tnum"))
    }
}

private fun isTabEmpty(
    tab: Int,
    watchlist: List<WatchlistRow>,
    ladder: LimitUpLadderOverview?,
    themes: List<ThemeSummaryRow>,
    flows: List<SectorFlowRow>,
    billboard: List<BillboardRow>,
): Boolean = when (tab) {
    0 -> watchlist.isEmpty()
    1 -> ladder == null
    4 -> themes.isEmpty()
    5 -> flows.isEmpty()
    else -> billboard.isEmpty()
}
