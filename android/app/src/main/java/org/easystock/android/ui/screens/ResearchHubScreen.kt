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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.easystock.android.ui.components.EmptyStateBox
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.SectionHeader
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.components.UnderlineTabBar
import org.easystock.android.ui.components.formatShortTime
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.BackendEndpoint
import org.easystock.core.backend.PortfolioExpectationDetail
import org.easystock.core.backend.PortfolioHoldingInput
import org.easystock.core.backend.PortfolioInspectionDetail
import org.easystock.core.backend.PortfolioInspectionItem
import org.easystock.core.backend.PortfolioOptimizationDetail
import org.easystock.core.backend.StockResearchItem
import org.easystock.core.backend.StockSuggestionItem
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private val HotBenchmarkStocks = listOf(
    "600519.SH" to "贵州茅台",
    "300750.SZ" to "宁德时代",
    "300308.SZ" to "中际旭创",
    "688256.SH" to "寒武纪",
    "300059.SZ" to "东方财富",
    "600036.SH" to "招商银行",
)

@Composable
fun ResearchHubScreen(
    endpoint: BackendEndpoint?,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var query by remember { mutableStateOf("") }
    var suggestions by remember { mutableStateOf<List<StockSuggestionItem>>(emptyList()) }
    var searching by remember { mutableStateOf(false) }

    var selectedTab by remember { mutableIntStateOf(0) }
    var reports by remember { mutableStateOf<List<StockResearchItem>>(emptyList()) }
    var inspections by remember { mutableStateOf<List<PortfolioInspectionItem>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }

    // Full Portfolio Inspection Detail & Create Sheet
    var activeInspectionId by remember { mutableStateOf<String?>(null) }
    var showNewPortfolioDialog by remember { mutableStateOf(false) }

    fun reload() {
        if (endpoint == null) return
        scope.launch {
            loading = true
            val repJob = async { apiClient.fetchStockResearchList() }
            val inspJob = async { apiClient.fetchPortfolioInspections() }
            repJob.await().onSuccess { reports = it }
            inspJob.await().onSuccess { inspections = it }
            loading = false
        }
    }

    LaunchedEffect(endpoint) { reload() }

    LaunchedEffect(query, endpoint) {
        val trimmed = query.trim()
        if (trimmed.isEmpty() || endpoint == null) {
            suggestions = emptyList()
            searching = false
            return@LaunchedEffect
        }
        searching = true
        delay(220)
        apiClient.suggestStocks(trimmed).onSuccess { suggestions = it }.onFailure { suggestions = emptyList() }
        searching = false
    }

    // Full native Portfolio Inspection Detail + AI Optimization + Tomorrow Expectation
    activeInspectionId?.let { inspId ->
        PortfolioInspectionDetailView(
            inspectionId = inspId,
            algoClient = algoClient,
            onBack = {
                activeInspectionId = null
                reload()
            },
            onSelectStock = onSelectStock,
        )
        return
    }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        // Persistent institutional search header
        Column(
            modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 14.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(10.dp))
                        .background(c.surfaceMuted)
                        .border(0.5.dp, c.border, RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    Icon(Icons.Outlined.Search, contentDescription = null, tint = c.textMuted, modifier = Modifier.size(18.dp))
                    Box(modifier = Modifier.weight(1f)) {
                        if (query.isEmpty()) {
                            Text("输入代码、简称或拼音，直达 K 线与买方研报", fontSize = 13.sp, color = c.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        BasicTextField(
                            value = query,
                            onValueChange = { query = it },
                            singleLine = true,
                            textStyle = TextStyle(fontSize = 14.sp, color = c.textPrimary),
                            cursorBrush = SolidColor(c.brand),
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                    if (query.isNotEmpty()) {
                        Icon(Icons.Outlined.Close, contentDescription = "清除", tint = c.textMuted, modifier = Modifier.size(18.dp).clickable { query = "" })
                    }
                }
                IconButton(onClick = { reload() }, enabled = !loading && endpoint != null, modifier = Modifier.size(34.dp)) {
                    Icon(Icons.Outlined.Refresh, contentDescription = "刷新", tint = c.textSecondary, modifier = Modifier.size(19.dp))
                }
            }

            if (query.isBlank()) {
                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    items(HotBenchmarkStocks, key = { it.first }) { (symbol, name) ->
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(c.surfaceMuted)
                                .border(0.5.dp, c.border, RoundedCornerShape(6.dp))
                                .clickable { onSelectStock(symbol, name) }
                                .padding(horizontal = 9.dp, vertical = 5.dp),
                        ) {
                            Text(name, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = c.textSecondary)
                        }
                    }
                }
            }
        }

        // Live search mode
        if (query.isNotBlank()) {
            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
            if (searching) {
                Box(modifier = Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand, modifier = Modifier.size(22.dp))
                }
            } else if (suggestions.isEmpty()) {
                Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                    EmptyStateBox(title = "未匹配到「$query」", subtitle = "请尝试输入 6 位股票代码（如 600519）或中文简称")
                }
            } else {
                LazyColumn(modifier = Modifier.fillMaxSize().background(c.surface)) {
                    itemsIndexed(suggestions, key = { _, it -> it.symbol }) { idx, item ->
                        if (idx > 0) HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable {
                                    query = ""
                                    onSelectStock(item.symbol, item.name)
                                }
                                .padding(horizontal = 14.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(item.name, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                Text(item.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                            }
                            if (item.market.isNotBlank()) TagBadge(item.market.uppercase(), c.brandSoft, c.brand)
                        }
                    }
                }
            }
            return
        }

        UnderlineTabBar(
            tabs = listOf("个股研报 (${reports.size})", "持仓体检与调仓 (${inspections.size})"),
            selectedIndex = selectedTab,
            onSelect = { selectedTab = it },
        )

        if (loading && reports.isEmpty() && inspections.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
            }
            return
        }

        when (selectedTab) {
            0 -> {
                if (reports.isEmpty()) {
                    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp)) {
                        item {
                            EmptyStateBox(
                                title = "暂无本地个股研报",
                                subtitle = "点击上方热门标的或搜索任意代码，即可免费生成「量化速览」或发起 Eino 买方深度研究",
                                actionLabel = "查看 贵州茅台 量化速览",
                                onAction = { onSelectStock("600519.SH", "贵州茅台") },
                            )
                        }
                    }
                } else {
                    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        items(reports, key = { it.id.ifBlank { it.symbol + it.updatedAt } }) { rep ->
                            FinanceCard(onClick = { onSelectStock(rep.symbol, rep.name) }) {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            Text(rep.name, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                            Text(rep.symbol, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                        }
                                        Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                                            rep.score?.let { sc -> TagBadge("${sc}分", c.accentAmberSoft, c.accentAmber) }
                                            TagBadge(levelLabel(rep.level), c.brandSoft, c.brand)
                                            TagBadge(statusLabel(rep.status), if (rep.status == "failed") c.upSoft else c.accentJadeSoft, if (rep.status == "failed") c.up else c.accentJade)
                                        }
                                    }
                                    if (rep.headline.isNotBlank()) {
                                        Text(rep.headline, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary, lineHeight = 20.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    }
                                    if (rep.thesis.isNotBlank()) {
                                        Text(rep.thesis, fontSize = 12.sp, color = c.textSecondary, lineHeight = 18.sp, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                    }
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            if (rep.decisionAction.isNotBlank()) TagBadge(rep.decisionAction, c.accentAmberSoft, c.accentAmber)
                                            if (rep.redFlags.isNotEmpty()) TagBadge("排雷 ${rep.redFlags.size}项", c.upSoft, c.up)
                                        }
                                        Text(formatShortTime(rep.updatedAt), fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 1: 持仓体检 + 新建体检 + AI 调仓优化 + 明日预期
            else -> {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(14.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    item {
                        Button(
                            onClick = { showNewPortfolioDialog = true },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                        ) {
                            Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("新建持仓结构体检（支持 AI 调仓优化）", fontWeight = FontWeight.SemiBold)
                        }
                    }

                    if (inspections.isEmpty()) {
                        item {
                            EmptyStateBox(
                                title = "暂无持仓体检记录",
                                subtitle = "添加你的当前持仓与仓位比例，系统自动量化计算 HHI 集中度、相关性、回撤风控，并生成逐股建议与 AI 调仓方案",
                            )
                        }
                    } else {
                        items(inspections, key = { it.id }) { item ->
                            FinanceCard(onClick = { activeInspectionId = item.id }) {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        SectionHeader(title = "持仓结构体检", subtitle = "${item.completedStocks}/${item.totalStocks}只", modifier = Modifier.weight(1f))
                                        item.totalScore?.let { score ->
                                            TagBadge(
                                                text = "%.0f分".format(score),
                                                backgroundColor = if (score >= 70) c.accentJadeSoft else c.accentAmberSoft,
                                                contentColor = if (score >= 70) c.accentJade else c.accentAmber,
                                            )
                                        } ?: TagBadge(statusLabel(item.status), c.brandSoft, c.brand)
                                    }
                                    if (item.holdings.isNotEmpty()) {
                                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            items(item.holdings.take(8)) { h -> TagBadge(h, c.surfaceMuted, c.textPrimary) }
                                        }
                                    }
                                    if (item.summary.isNotBlank()) {
                                        Text(item.summary, fontSize = 13.sp, lineHeight = 19.sp, color = c.textSecondary, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                    }
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                        Text("点击查看详情 · AI 调仓优化 & 明日预期", fontSize = 11.sp, color = c.brand)
                                        Text(formatShortTime(item.updatedAt), fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showNewPortfolioDialog) {
        CreatePortfolioInspectionDialog(
            algoClient = algoClient,
            onDismiss = { showNewPortfolioDialog = false },
            onCreated = { createdId ->
                showNewPortfolioDialog = false
                activeInspectionId = createdId
            },
        )
    }
}

@Composable
private fun CreatePortfolioInspectionDialog(
    algoClient: AlgorithmApiClient,
    onDismiss: () -> Unit,
    onCreated: (String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var profile by remember { mutableStateOf("balanced") }
    var level by remember { mutableStateOf("quantitative") }
    var symInput by remember { mutableStateOf("") }
    var weightInput by remember { mutableStateOf("25") }
    var costInput by remember { mutableStateOf("") }
    val holdings = remember { mutableStateListOf<PortfolioHoldingInput>() }
    var busy by remember { mutableStateOf(false) }
    var errMsg by remember { mutableStateOf<String?>(null) }

    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = c.surface,
        title = { Text("新建持仓体检", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary) },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text("风格偏好", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textSecondary)
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                    listOf("steady" to "稳重", "balanced" to "均衡", "aggressive" to "激进").forEach { (k, label) ->
                        val active = profile == k
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(7.dp))
                                .background(if (active) c.brandSoft else c.surfaceMuted)
                                .clickable { profile = k }
                                .padding(vertical = 7.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(label, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = if (active) c.brand else c.textSecondary)
                        }
                    }
                }

                Text("个股分析深度", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textSecondary)
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                    listOf("quantitative" to "量化免Key", "quick" to "快速AI", "standard" to "标准AI").forEach { (k, label) ->
                        val active = level == k
                        Box(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(7.dp))
                                .background(if (active) c.accentJadeSoft else c.surfaceMuted)
                                .clickable { level = k }
                                .padding(vertical = 7.dp),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(label, fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = if (active) c.accentJade else c.textSecondary)
                        }
                    }
                }

                HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                OutlinedTextField(
                    value = symInput,
                    onValueChange = { symInput = it },
                    singleLine = true,
                    modifier = Modifier.fillMaxWidth(),
                    label = { Text("股票/ETF代码（如 600519.SH）", fontSize = 11.sp) },
                )
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    OutlinedTextField(
                        value = weightInput,
                        onValueChange = { weightInput = it.filter { ch -> ch.isDigit() } },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        label = { Text("仓位%", fontSize = 11.sp) },
                    )
                    OutlinedTextField(
                        value = costInput,
                        onValueChange = { costInput = it },
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        label = { Text("成本价(选填)", fontSize = 11.sp) },
                    )
                }
                OutlinedButton(
                    modifier = Modifier.fillMaxWidth(),
                    enabled = symInput.isNotBlank() && (weightInput.toIntOrNull() ?: 0) > 0,
                    onClick = {
                        val w = (weightInput.toIntOrNull() ?: 20).coerceIn(1, 100)
                        holdings.add(
                            PortfolioHoldingInput(
                                symbol = symInput.trim().uppercase(),
                                name = "",
                                weightPercent = w,
                                costPrice = costInput.toDoubleOrNull(),
                            ),
                        )
                        symInput = ""
                        costInput = ""
                    },
                ) {
                    Text("+ 添加到持仓清单 (${holdings.sumOf { it.weightPercent }}%)", fontSize = 12.sp, color = c.brand)
                }

                holdings.forEachIndexed { idx, h ->
                    Row(
                        modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).background(c.surfaceMuted).padding(horizontal = 8.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("${h.symbol} · ${h.weightPercent}%", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                        Text("移除", fontSize = 11.sp, color = c.up, modifier = Modifier.clickable { holdings.removeAt(idx) })
                    }
                }

                errMsg?.let { Text(it, fontSize = 11.sp, color = c.up) }
            }
        },
        confirmButton = {
            TextButton(
                enabled = !busy && holdings.isNotEmpty(),
                onClick = {
                    scope.launch {
                        busy = true
                        errMsg = null
                        algoClient.createPortfolioInspection(
                            traderProfile = profile,
                            holdings = holdings.toList(),
                            researchLevel = level,
                        ).onSuccess { created ->
                            onCreated(created.id)
                        }.onFailure { err ->
                            errMsg = err.message ?: "启动体检失败"
                        }
                        busy = false
                    }
                },
            ) {
                Text(if (busy) "提交中…" else "开始体检", color = c.brand, fontWeight = FontWeight.Bold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消", color = c.textSecondary) }
        },
    )
}

@Composable
private fun PortfolioInspectionDetailView(
    inspectionId: String,
    algoClient: AlgorithmApiClient,
    onBack: () -> Unit,
    onSelectStock: (symbol: String, name: String) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var detail by remember(inspectionId) { mutableStateOf<PortfolioInspectionDetail?>(null) }
    var optimization by remember(inspectionId) { mutableStateOf<PortfolioOptimizationDetail?>(null) }
    var expectation by remember(inspectionId) { mutableStateOf<PortfolioExpectationDetail?>(null) }
    var actionNotice by remember(inspectionId) { mutableStateOf<String?>(null) }
    var optBusy by remember(inspectionId) { mutableStateOf(false) }
    var expBusy by remember(inspectionId) { mutableStateOf(false) }

    LaunchedEffect(inspectionId) {
        algoClient.fetchPortfolioInspectionDetail(inspectionId).onSuccess { detail = it }
        algoClient.fetchPortfolioOptimizations(inspectionId).onSuccess { list ->
            val first = list.firstOrNull()
            if (first != null) {
                algoClient.fetchPortfolioOptimizationDetail(first.id).onSuccess { optimization = it }
            }
        }
    }

    // Poll while inspection or optimization is running
    LaunchedEffect(detail?.status, optimization?.id, optimization?.status) {
        val dRunning = detail?.status in setOf("queued", "running", "pending")
        val oRunning = optimization?.status in setOf("queued", "running", "pending")
        if (dRunning || oRunning) {
            delay(3_000)
            if (dRunning) algoClient.fetchPortfolioInspectionDetail(inspectionId).onSuccess { detail = it }
            if (oRunning && !optimization?.id.isNullOrBlank()) {
                algoClient.fetchPortfolioOptimizationDetail(optimization!!.id).onSuccess { optimization = it }
            }
        }
    }

    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        Row(modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 6.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.textPrimary)
            }
            Text("持仓体检 · 调仓优化 · 明日预期", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        val d = detail
        if (d == null) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
            }
            return
        }

        LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            // 1. Quantitative Portfolio Metrics Card
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                Text("组合健康诊断", fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                TagBadge(statusLabel(d.status), c.brandSoft, c.brand)
                            }
                            d.totalScore?.let {
                                Text("${it}分", fontSize = 20.sp, fontWeight = FontWeight.Bold, color = if (it >= 70) c.up else c.accentAmber, style = TextStyle(fontFeatureSettings = "tnum"))
                            }
                        }

                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            PortfolioMiniStat("抗风险", "${d.riskResilienceScore}")
                            PortfolioMiniStat("分散度", "${d.diversificationScore}")
                            PortfolioMiniStat("风格匹配", "${d.styleMatchScore}")
                            PortfolioMiniStat("仓位/现金", "${d.totalPositionPct}%/${d.cashPct}%")
                        }

                        if (d.executiveSummary.isNotBlank()) {
                            Text(d.executiveSummary, fontSize = 13.sp, lineHeight = 20.sp, color = c.textPrimary)
                        }
                        if (d.error.isNotBlank()) Text("异常：${d.error}", fontSize = 12.sp, color = c.up)

                        if (d.styleBreaches.isNotEmpty() || d.primaryRisks.isNotEmpty()) {
                            Column(modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.upSoft).padding(10.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                                Text("组合风控与违例提示", fontSize = 12.sp, fontWeight = FontWeight.Bold, color = c.up)
                                (d.styleBreaches + d.primaryRisks).take(6).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary, lineHeight = 17.sp) }
                            }
                        }
                    }
                }
            }

            // 2. Per-Holding AI Conclusions
            if (d.holdingAdvice.isNotEmpty()) {
                item { SectionHeader(title = "逐股诊断与操作建议", subtitle = "${d.holdingAdvice.size}只") }
                items(d.holdingAdvice, key = { it.symbol }) { h ->
                    FinanceCard(onClick = { onSelectStock(h.symbol, h.symbol) }) {
                        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Text(h.symbol, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                    if (h.role.isNotBlank()) TagBadge(h.role, c.surfaceMuted, c.textSecondary)
                                }
                                if (h.action.isNotBlank()) TagBadge(h.action, c.brandSoft, c.brand)
                            }
                            if (h.conclusion.isNotBlank()) Text(h.conclusion, fontSize = 12.sp, color = c.textPrimary, lineHeight = 18.sp)
                            if (h.invalidation.isNotBlank()) Text("失效条件：${h.invalidation}", fontSize = 11.sp, color = c.up)
                        }
                    }
                }
            }

            // 3. AI Portfolio Optimization + Tomorrow Expectation Action Bar
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(title = "AI 深度组合引擎")
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            Button(
                                modifier = Modifier.weight(1f),
                                enabled = !optBusy && d.status in setOf("succeeded", "completed"),
                                shape = RoundedCornerShape(9.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                                onClick = {
                                    scope.launch {
                                        optBusy = true
                                        actionNotice = "正在启动全市场初筛 + AI 调仓优化…"
                                        algoClient.triggerPortfolioOptimization(inspectionId)
                                            .onSuccess {
                                                optimization = it
                                                actionNotice = null
                                            }
                                            .onFailure { actionNotice = "调仓优化启动失败：${it.message}" }
                                        optBusy = false
                                    }
                                },
                            ) {
                                Text(if (optBusy) "优化中…" else "AI 调仓优化", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                            }
                            OutlinedButton(
                                modifier = Modifier.weight(1f),
                                enabled = !expBusy,
                                shape = RoundedCornerShape(9.dp),
                                onClick = {
                                    scope.launch {
                                        expBusy = true
                                        val today = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
                                        actionNotice = "正在结合大V复盘生成明日持仓预期…"
                                        algoClient.triggerPortfolioExpectation(today, inspectionId)
                                            .onSuccess {
                                                expectation = it
                                                actionNotice = null
                                            }
                                            .onFailure { actionNotice = "明日预期失败：${it.message}" }
                                        expBusy = false
                                    }
                                },
                            ) {
                                Text(if (expBusy) "推演中…" else "明日持仓预期", fontSize = 12.sp, color = c.brand, fontWeight = FontWeight.SemiBold)
                            }
                        }

                        actionNotice?.let { Text(it, fontSize = 12.sp, color = if (it.contains("失败")) c.up else c.brand) }

                        optimization?.let { opt ->
                            Column(
                                modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.surfaceMuted).padding(10.dp),
                                verticalArrangement = Arrangement.spacedBy(5.dp),
                            ) {
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                    Text("AI 调仓优化方案", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.brand)
                                    TagBadge(statusLabel(opt.status), c.brandSoft, c.brand)
                                }
                                if (opt.summary.isNotBlank()) Text(opt.summary, fontSize = 12.sp, color = c.textPrimary, lineHeight = 18.sp)
                                if (opt.error.isNotBlank()) Text(opt.error, fontSize = 11.sp, color = c.up)
                                opt.allocations.forEach { a ->
                                    Text(
                                        text = "• ${a.symbol} 目标 ${a.preferredWeight}% (${a.minWeight}~${a.maxWeight}%) ${a.action}：${a.reason}",
                                        fontSize = 12.sp,
                                        color = c.textSecondary,
                                        lineHeight = 17.sp,
                                    )
                                }
                            }
                        }

                        expectation?.let { exp ->
                            Column(
                                modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).background(c.accentJadeSoft).padding(10.dp),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Text("明日持仓预期推演 (${exp.summaryDate})", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.accentJade)
                                if (exp.headline.isNotBlank()) Text(exp.headline, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                if (exp.overallView.isNotBlank()) Text(exp.overallView, fontSize = 12.sp, color = c.textSecondary)
                                exp.actionLines.take(6).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary) }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PortfolioMiniStat(label: String, value: String) {
    val c = LocalEasyStockColors.current
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(value, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, style = TextStyle(fontFeatureSettings = "tnum"))
        Text(label, fontSize = 10.sp, color = c.textMuted)
    }
}
