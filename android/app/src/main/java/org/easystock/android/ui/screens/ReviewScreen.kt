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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.AddLink
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.EditNote
import androidx.compose.material.icons.outlined.Sync
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.async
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
import org.easystock.core.backend.DailySummaryView
import org.easystock.core.backend.MasteryDocumentItem
import org.easystock.core.backend.MasteryTraderItem
import org.easystock.core.backend.ReviewJournalItem
import org.easystock.core.backend.ReviewPostItem
import org.easystock.core.backend.ReviewValidationItem
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun ReviewScreen(
    endpoint: BackendEndpoint?,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()

    var selectedTab by remember { mutableIntStateOf(0) }
    var dailySummary by remember { mutableStateOf<DailySummaryView?>(null) }
    var dailyValidation by remember { mutableStateOf<ReviewValidationItem?>(null) }
    var posts by remember { mutableStateOf<List<ReviewPostItem>>(emptyList()) }
    var journals by remember { mutableStateOf<List<ReviewJournalItem>>(emptyList()) }
    var traders by remember { mutableStateOf<List<MasteryTraderItem>>(emptyList()) }
    var loading by remember { mutableStateOf(false) }
    var busyNotice by remember { mutableStateOf<String?>(null) }

    var showImportDialog by remember { mutableStateOf(false) }
    var importUrl by remember { mutableStateOf("") }
    var showNewJournalDialog by remember { mutableStateOf(false) }
    var journalTitle by remember { mutableStateOf("") }
    var journalBody by remember { mutableStateOf("") }

    var activePost by remember { mutableStateOf<ReviewPostItem?>(null) }
    var activeTrader by remember { mutableStateOf<MasteryTraderItem?>(null) }
    var activeTraderDocs by remember { mutableStateOf<List<MasteryDocumentItem>>(emptyList()) }
    var activeDocIndex by remember { mutableIntStateOf(0) }
    var loadingDocs by remember { mutableStateOf(false) }

    fun reloadAll() {
        if (endpoint == null) return
        scope.launch {
            loading = true
            val sumJob = async { apiClient.fetchDailySummary() }
            val valJob = async { algoClient.fetchDailyValidation() }
            val postJob = async { apiClient.fetchReviewPosts() }
            val jrnJob = async { algoClient.fetchReviewJournals() }
            val masteryJob = async { apiClient.fetchMasteryTraders() }
            sumJob.await().onSuccess { dailySummary = it }
            valJob.await().onSuccess { dailyValidation = it }
            postJob.await().onSuccess { posts = it }
            jrnJob.await().onSuccess { journals = it }
            masteryJob.await().onSuccess { traders = it }
            loading = false
        }
    }

    LaunchedEffect(endpoint) { reloadAll() }

    LaunchedEffect(activeTrader?.id) {
        val t = activeTrader ?: return@LaunchedEffect
        loadingDocs = true
        activeDocIndex = 0
        activeTraderDocs = emptyList()
        apiClient.fetchMasteryTraderDocs(t.id).onSuccess { activeTraderDocs = it }
        loadingDocs = false
    }

    // Native Article Reader with 1-Tap AI Summarize
    activePost?.let { post ->
        NativeArticleReader(
            title = post.title.ifBlank { post.authorName },
            subtitle = "${sourceDisplayName(post.source)} · ${post.authorName} · ${formatShortTime(post.publishedAt)}",
            aiSummary = post.aiSummary,
            keyPoints = post.aiKeyPoints,
            bodyText = post.contentText,
            onAnalyzeWithAI = {
                scope.launch {
                    busyNotice = "正在调用 Eino 对该篇文章进行 AI 精读提炼…"
                    algoClient.analyzeReviewPost(post.id)
                        .onSuccess {
                            busyNotice = "AI 精读已完成"
                            reloadAll()
                        }
                        .onFailure { busyNotice = "AI 精读失败：${it.message}" }
                }
            },
            onBack = { activePost = null },
        )
        return
    }

    // Native Trader Mastery Reader
    activeTrader?.let { trader ->
        Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
            Row(modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 6.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = { activeTrader = null }) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.textPrimary)
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text(trader.name, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                    Text("${trader.documentCount} 篇精选语录与心法 · 约 ${trader.readingMinutes} 分钟", fontSize = 11.sp, color = c.textMuted)
                }
            }
            HorizontalDivider(thickness = 0.5.dp, color = c.divider)

            if (loadingDocs) {
                Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
                }
            } else if (activeTraderDocs.isEmpty()) {
                Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                    EmptyStateBox(title = "暂无文档内容", subtitle = "未找到该游资的心法文本")
                }
            } else {
                if (activeTraderDocs.size > 1) {
                    UnderlineTabBar(
                        tabs = activeTraderDocs.mapIndexed { idx, d -> d.title.ifBlank { "第${idx + 1}篇" } },
                        selectedIndex = activeDocIndex.coerceIn(0, activeTraderDocs.lastIndex),
                        onSelect = { activeDocIndex = it },
                    )
                }
                val doc = activeTraderDocs[activeDocIndex.coerceIn(0, activeTraderDocs.lastIndex)]
                Column(modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (doc.title.isNotBlank()) Text(doc.title, fontSize = 17.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, lineHeight = 24.sp)
                    FinanceCard {
                        Text(doc.content, fontSize = 14.sp, lineHeight = 23.sp, color = c.textPrimary, modifier = Modifier.padding(15.dp))
                    }
                }
            }
        }
        return
    }

    // Main Review Shell
    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        UnderlineTabBar(
            tabs = listOf("每日共识", "大V原文 (${posts.size})", "复盘日记 (${journals.size})", "游资心法 (${traders.size})"),
            selectedIndex = selectedTab,
            onSelect = { selectedTab = it },
        )

        if (selectedTab in 0..1) {
            Row(
                modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 14.dp, vertical = 8.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                ReviewActionPill(Icons.Outlined.AddLink, "导入链接", Modifier.weight(1f)) { showImportDialog = true }
                ReviewActionPill(Icons.Outlined.Sync, "同步大V", Modifier.weight(1f)) {
                    scope.launch {
                        busyNotice = "正在同步已关注大V最新文章…"
                        apiClient.triggerReviewSync()
                            .onSuccess { busyNotice = "已触发同步，稍后刷新可见"; reloadAll() }
                            .onFailure { busyNotice = "同步失败：${it.message}" }
                    }
                }
                ReviewActionPill(Icons.Outlined.AutoAwesome, "生成共识", Modifier.weight(1f), highlight = true) {
                    scope.launch {
                        busyNotice = "正在调用 Eino 汇总当日大V复盘共识…"
                        apiClient.triggerDailySummary()
                            .onSuccess { busyNotice = "当日复盘共识已更新"; reloadAll() }
                            .onFailure { busyNotice = "生成失败：${it.message}" }
                    }
                }
            }
            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
        }

        busyNotice?.let { msg ->
            Row(
                modifier = Modifier.fillMaxWidth().background(c.brandSoft).padding(horizontal = 14.dp, vertical = 7.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(msg, fontSize = 12.sp, color = c.brand, modifier = Modifier.weight(1f))
                Text("知道了", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = c.brand, modifier = Modifier.clickable { busyNotice = null })
            }
        }

        if (loading && dailySummary == null && posts.isEmpty() && traders.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(strokeWidth = 2.dp, color = c.brand)
            }
            return
        }

        when (selectedTab) {
            // 0: 每日共识 + AI 观点准确率验证
            0 -> {
                LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    val sum = dailySummary
                    if (sum == null) {
                        item {
                            EmptyStateBox(
                                title = "尚未生成今日大V共识",
                                subtitle = "点击上方「导入链接」粘贴微信/雪球/淘股吧/X 文章，或在系统分享菜单直接转发到 easy-stock，再点击「生成共识」",
                                actionLabel = "导入首篇复盘文章",
                                onAction = { showImportDialog = true },
                            )
                        }
                    } else {
                        item {
                            FinanceCard {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Text("今日盘后共识简报", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                        if (sum.marketRegime.isNotBlank()) TagBadge(sum.marketRegime, c.brandSoft, c.brand)
                                    }
                                    Text("${sum.tradeDate} · 覆盖 ${sum.authorCount} 位作者 / ${sum.articleCount} 篇文章", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    Text(sum.executiveSummary, fontSize = 14.sp, lineHeight = 21.sp, color = c.textPrimary)
                                }
                            }
                        }
                        if (sum.consensus.isNotEmpty()) item { BulletInsightCard("主线共识", sum.consensus, c.brand) }
                        if (sum.disagreements.isNotEmpty()) item { BulletInsightCard("核心分歧", sum.disagreements, c.accentAmber) }
                        if (sum.scenarios.isNotEmpty()) item { BulletInsightCard("次日应对推演", sum.scenarios, c.accentJade) }
                    }

                    // AI Daily Validation Card (大V观点准确率回测验证)
                    item {
                        FinanceCard {
                            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                    Text("大V 观点准确率 AI 验证", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(c.brandSoft)
                                            .clickable {
                                                scope.launch {
                                                    busyNotice = "正在对照真实收盘行情回测验证昨日大V观点…"
                                                    algoClient.triggerDailyValidation()
                                                        .onSuccess { busyNotice = "AI 观点验证已触发"; reloadAll() }
                                                        .onFailure { busyNotice = "验证失败：${it.message}" }
                                                }
                                            }
                                            .padding(horizontal = 9.dp, vertical = 5.dp),
                                    ) {
                                        Text("AI 回测验证", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = c.brand)
                                    }
                                }
                                dailyValidation?.let { v ->
                                    if (v.hitRate != null) TagBadge("综合命中率 ${"%.0f%%".format(v.hitRate!! * 100)}", c.accentJadeSoft, c.accentJade)
                                    if (v.headline.isNotBlank()) Text(v.headline, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                    if (v.summary.isNotBlank()) Text(v.summary, fontSize = 12.sp, color = c.textSecondary, lineHeight = 18.sp)
                                    v.highlights.take(4).forEach { Text("• $it", fontSize = 12.sp, color = c.textPrimary) }
                                } ?: Text(
                                    "自动对比昨日大V预判与今日实际指数/主线走势，量化识别高胜率观点与误判盲区。",
                                    fontSize = 12.sp,
                                    color = c.textMuted,
                                )
                            }
                        }
                    }
                }
            }

            // 1: 大V原文
            1 -> {
                if (posts.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                        EmptyStateBox(title = "暂无已归档的大V原文", subtitle = "在设置中登录雪球/淘股吧/X 后点「同步大V」，或直接导入链接", actionLabel = "立即导入链接", onAction = { showImportDialog = true })
                    }
                } else {
                    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        items(posts, key = { it.id.ifBlank { it.title + it.publishedAt } }) { post ->
                            FinanceCard(onClick = { activePost = post }) {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(7.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            TagBadge(sourceDisplayName(post.source), c.brandSoft, c.brand)
                                            Text(post.authorName, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                        }
                                        Text(formatShortTime(post.publishedAt), fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                    if (post.title.isNotBlank()) {
                                        Text(post.title, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    }
                                    val preview = post.aiSummary.ifBlank { post.contentText }
                                    if (preview.isNotBlank()) {
                                        Text(preview, fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary, maxLines = 3, overflow = TextOverflow.Ellipsis)
                                    }
                                    if (post.aiKeyPoints.isNotEmpty()) {
                                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            items(post.aiKeyPoints.take(3)) { pt -> TagBadge(pt.take(18), c.accentJadeSoft, c.accentJade) }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 2: 盘后复盘日记
            2 -> {
                LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    item {
                        Button(
                            onClick = { showNewJournalDialog = true },
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(10.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                        ) {
                            Icon(Icons.Outlined.EditNote, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.size(6.dp))
                            Text("写今日盘后复盘日记", fontWeight = FontWeight.SemiBold)
                        }
                    }
                    if (journals.isEmpty()) {
                        item {
                            EmptyStateBox(title = "暂无复盘日记", subtitle = "记录每日交割得失、情绪节拍与次日交易计划，全部本地 SQLite 隐私保存")
                        }
                    } else {
                        items(journals, key = { it.id.ifBlank { it.tradeDate + it.title } }) { j ->
                            FinanceCard {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                        Text(j.title.ifBlank { j.tradeDate }, fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                        Text(j.tradeDate, fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                    Text(j.content, fontSize = 13.sp, lineHeight = 20.sp, color = c.textSecondary)
                                }
                            }
                        }
                    }
                }
            }

            // 3: 游资心法库
            else -> {
                if (traders.isEmpty()) {
                    Box(modifier = Modifier.fillMaxSize().padding(14.dp)) {
                        EmptyStateBox(title = "正在加载游资心法库", subtitle = "内置多位一线游资交割复盘与交易体系原文")
                    }
                } else {
                    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        items(traders, key = { it.id }) { trader ->
                            FinanceCard(onClick = { activeTrader = trader }) {
                                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(7.dp)) {
                                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
                                        Text(trader.name, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                                        Text("${trader.documentCount}篇 · ${trader.readingMinutes}分钟", fontSize = 11.sp, color = c.textMuted, style = TextStyle(fontFeatureSettings = "tnum"))
                                    }
                                    if (trader.tags.isNotEmpty()) {
                                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                            items(trader.tags.take(4)) { tag -> TagBadge(tag, c.accentAmberSoft, c.accentAmber) }
                                        }
                                    }
                                    if (trader.quote.isNotBlank()) {
                                        Text("“${trader.quote}”", fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    if (showImportDialog) {
        AlertDialog(
            onDismissRequest = { showImportDialog = false },
            containerColor = c.surface,
            title = { Text("导入大V复盘文章", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("支持微信公众号、雪球、淘股吧、X (Twitter) 帖子链接，解析后自动存入本地复盘库。", fontSize = 12.sp, color = c.textSecondary)
                    OutlinedTextField(value = importUrl, onValueChange = { importUrl = it }, singleLine = true, modifier = Modifier.fillMaxWidth(), placeholder = { Text("https://mp.weixin.qq.com/s/...", fontSize = 13.sp) })
                }
            },
            confirmButton = {
                TextButton(
                    enabled = importUrl.isNotBlank(),
                    onClick = {
                        val url = importUrl.trim()
                        showImportDialog = false
                        importUrl = ""
                        scope.launch {
                            busyNotice = "正在导入并解析链接…"
                            apiClient.importReviewUrl(url)
                                .onSuccess { busyNotice = "导入成功，已归档至大V原文"; selectedTab = 1; reloadAll() }
                                .onFailure { busyNotice = "导入失败：${it.message}" }
                        }
                    },
                ) { Text("开始导入", color = c.brand, fontWeight = FontWeight.Bold) }
            },
            dismissButton = { TextButton(onClick = { showImportDialog = false }) { Text("取消", color = c.textSecondary) } },
        )
    }

    if (showNewJournalDialog) {
        AlertDialog(
            onDismissRequest = { showNewJournalDialog = false },
            containerColor = c.surface,
            title = { Text("记录盘后复盘日记", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value = journalTitle, onValueChange = { journalTitle = it }, singleLine = true, modifier = Modifier.fillMaxWidth(), label = { Text("标题", fontSize = 12.sp) })
                    OutlinedTextField(value = journalBody, onValueChange = { journalBody = it }, minLines = 4, maxLines = 8, modifier = Modifier.fillMaxWidth(), label = { Text("今日操作、情绪判断与明日预案", fontSize = 12.sp) })
                }
            },
            confirmButton = {
                TextButton(
                    enabled = journalBody.isNotBlank(),
                    onClick = {
                        val today = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
                        val t = journalTitle.ifBlank { "$today 盘后复盘" }
                        val b = journalBody
                        showNewJournalDialog = false
                        journalTitle = ""
                        journalBody = ""
                        scope.launch {
                            algoClient.saveReviewJournal(today, t, b)
                                .onSuccess { busyNotice = "复盘日记已保存"; reloadAll() }
                                .onFailure { busyNotice = "保存失败：${it.message}" }
                        }
                    },
                ) { Text("保存日记", color = c.brand, fontWeight = FontWeight.Bold) }
            },
            dismissButton = { TextButton(onClick = { showNewJournalDialog = false }) { Text("取消", color = c.textSecondary) } },
        )
    }
}

@Composable
private fun ReviewActionPill(icon: ImageVector, label: String, modifier: Modifier = Modifier, highlight: Boolean = false, onClick: () -> Unit) {
    val c = LocalEasyStockColors.current
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(8.dp))
            .background(if (highlight) c.brandSoft else c.surfaceMuted)
            .border(0.5.dp, if (highlight) c.brand.copy(alpha = 0.25f) else c.border, RoundedCornerShape(8.dp))
            .clickable(onClick = onClick)
            .padding(vertical = 8.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(icon, contentDescription = null, tint = if (highlight) c.brand else c.textSecondary, modifier = Modifier.size(15.dp))
        Spacer(Modifier.size(4.dp))
        Text(label, fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = if (highlight) c.brand else c.textPrimary)
    }
}

@Composable
private fun BulletInsightCard(title: String, items: List<String>, accent: Color) {
    val c = LocalEasyStockColors.current
    FinanceCard {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(7.dp)) {
            SectionHeader(title = title)
            items.forEach { text ->
                Row(horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                    Text("•", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = accent)
                    Text(text, fontSize = 13.sp, lineHeight = 20.sp, color = c.textPrimary, modifier = Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun NativeArticleReader(
    title: String,
    subtitle: String,
    aiSummary: String,
    keyPoints: List<String>,
    bodyText: String,
    onAnalyzeWithAI: () -> Unit,
    onBack: () -> Unit,
) {
    val c = LocalEasyStockColors.current
    Column(modifier = Modifier.fillMaxSize().background(c.canvas)) {
        Row(modifier = Modifier.fillMaxWidth().background(c.surface).padding(horizontal = 6.dp, vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.textPrimary)
            }
            Column(modifier = Modifier.weight(1f)) {
                Text(title, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = c.textPrimary, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(subtitle, fontSize = 11.sp, color = c.textMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Box(
                modifier = Modifier
                    .padding(end = 8.dp)
                    .clip(RoundedCornerShape(7.dp))
                    .background(c.brandSoft)
                    .clickable(onClick = onAnalyzeWithAI)
                    .padding(horizontal = 9.dp, vertical = 5.dp),
            ) {
                Text("AI 精读", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = c.brand)
            }
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        Column(modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(14.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            if (aiSummary.isNotBlank() || keyPoints.isNotEmpty()) {
                FinanceCard {
                    Column(modifier = Modifier.fillMaxWidth().background(c.brandSoft.copy(alpha = 0.45f)).padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("AI 核心提炼", fontSize = 13.sp, fontWeight = FontWeight.Bold, color = c.brand)
                        if (aiSummary.isNotBlank()) Text(aiSummary, fontSize = 13.sp, lineHeight = 20.sp, color = c.textPrimary)
                        keyPoints.forEach { kp -> Text("• $kp", fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary) }
                    }
                }
            }
            FinanceCard {
                Text(bodyText.ifBlank { "暂无正文内容" }, fontSize = 14.sp, lineHeight = 23.sp, color = c.textPrimary, modifier = Modifier.padding(15.dp))
            }
        }
    }
}

private fun sourceDisplayName(source: String): String = when (source.lowercase()) {
    "wechat", "weixin" -> "公众号"
    "xueqiu" -> "雪球"
    "taoguba" -> "淘股吧"
    "x", "twitter" -> "X"
    else -> source.ifBlank { "复盘" }
}
