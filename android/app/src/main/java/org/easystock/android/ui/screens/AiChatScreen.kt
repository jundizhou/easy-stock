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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Send
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material.icons.outlined.AddComment
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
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
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AiStreamEvent
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.BackendEndpoint
import org.easystock.core.backend.LLMSettingsSnapshot
import org.easystock.core.backend.NativeAiChatClient

private data class ChatBubble(
    val id: String,
    val role: String, // "user" | "assistant"
    val content: String = "",
    val reasoning: String = "",
    val statusText: String = "",
    val streaming: Boolean = false,
    val error: String = "",
    val model: String = "",
    val totalTokens: Int = 0,
)

private val StarterPrompts = listOf(
    "今日 A 股主线速览" to "请结合今日核心指数、连板梯队与主线板块，梳理当前市场情绪周期与明日重点观察方向。",
    "个股基本面排雷" to "请帮我用买方排雷视角拆解贵州茅台（600519.SH）当前估值锚点、现金流质量与主要风险。",
    "短线连板情绪周期" to "请分析当前涨停生态、最高连板高度和炸板率，判断现在属于冰点、启动、发酵还是退潮阶段。",
    "盘后复盘清单模板" to "请给我一份适合 A 股短线与波段双轨交易者的 15 分钟盘后复盘框架。",
)

@Composable
fun AiChatScreen(
    endpoint: BackendEndpoint?,
    apiClient: BackendApiClient,
    aiChatClient: NativeAiChatClient,
    pendingPrompt: String?,
    pendingAnalysisId: String?,
    onConsumePendingPrompt: () -> Unit,
    onOpenModelSettings: () -> Unit,
) {
    val c = LocalEasyStockColors.current
    val scope = rememberCoroutineScope()
    val listState = rememberLazyListState()

    val messages = remember { mutableStateListOf<ChatBubble>() }
    var inputText by remember { mutableStateOf("") }
    var sessionId by remember { mutableStateOf<String?>(null) }
    var settings by remember { mutableStateOf<LLMSettingsSnapshot?>(null) }
    var activeJob by remember { mutableStateOf<Job?>(null) }
    val isStreaming = activeJob?.isActive == true

    LaunchedEffect(endpoint) {
        if (endpoint != null) {
            apiClient.fetchLLMSettings().onSuccess { settings = it }
        }
    }

    fun sendPrompt(text: String, analysisId: String? = null) {
        val trimmed = text.trim()
        if (trimmed.isEmpty() || activeJob?.isActive == true) return
        val userId = "u-${System.currentTimeMillis()}"
        val assistantId = "a-${System.currentTimeMillis() + 1}"
        messages.add(ChatBubble(id = userId, role = "user", content = trimmed))
        messages.add(
            ChatBubble(
                id = assistantId,
                role = "assistant",
                statusText = "正在连接本地 CloudWeGo Eino 引擎…",
                streaming = true,
            ),
        )
        inputText = ""

        fun updateAssistant(transform: (ChatBubble) -> ChatBubble) {
            val idx = messages.indexOfLast { it.id == assistantId }
            if (idx >= 0) messages[idx] = transform(messages[idx])
        }

        activeJob = scope.launch {
            aiChatClient.streamPrompt(
                prompt = trimmed,
                existingSessionId = sessionId,
                configurationId = settings?.configurationId?.takeIf { it.isNotBlank() },
                analysisId = analysisId,
            ).collect { ev ->
                when (ev) {
                    is AiStreamEvent.SessionBound -> sessionId = ev.sessionId
                    is AiStreamEvent.Status -> updateAssistant { it.copy(statusText = ev.text) }
                    is AiStreamEvent.ReasoningDelta -> updateAssistant {
                        it.copy(reasoning = it.reasoning + ev.delta, statusText = "深度思考中…")
                    }
                    is AiStreamEvent.AnswerDelta -> updateAssistant {
                        it.copy(content = it.content + ev.delta, statusText = "")
                    }
                    is AiStreamEvent.Completed -> updateAssistant {
                        it.copy(
                            content = ev.content.ifBlank { it.content },
                            reasoning = ev.reasoning.ifBlank { it.reasoning },
                            statusText = "",
                            streaming = false,
                            model = ev.model.ifBlank { settings?.model.orEmpty() },
                            totalTokens = ev.totalTokens,
                        )
                    }
                    is AiStreamEvent.Failed -> updateAssistant {
                        it.copy(
                            error = ev.message,
                            statusText = "",
                            streaming = false,
                        )
                    }
                }
            }
            updateAssistant { if (it.streaming) it.copy(streaming = false, statusText = "") else it }
        }
    }

    LaunchedEffect(pendingPrompt, endpoint) {
        val p = pendingPrompt?.takeIf { it.isNotBlank() } ?: return@LaunchedEffect
        if (endpoint != null) {
            onConsumePendingPrompt()
            sendPrompt(p, pendingAnalysisId)
        }
    }

    LaunchedEffect(messages.size, messages.lastOrNull()?.content?.length) {
        if (messages.isNotEmpty()) {
            listState.animateScrollToItem(messages.lastIndex)
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(c.canvas)
            .imePadding(),
    ) {
        // Slim engine status bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .padding(horizontal = 14.dp, vertical = 9.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp),
                modifier = Modifier
                    .weight(1f)
                    .clickable(onClick = onOpenModelSettings),
            ) {
                val ready = settings?.agentConfigured == true || settings?.apiKeyConfigured == true
                Box(
                    modifier = Modifier
                        .size(8.dp)
                        .clip(CircleShape)
                        .background(if (ready) c.accentJade else c.accentAmber),
                )
                Text(
                    text = if (ready) {
                        val rt = (settings?.runtime ?: "eino").uppercase()
                        val md = settings?.model?.ifBlank { settings?.provider.orEmpty() }.orEmpty()
                        "$rt · $md"
                    } else {
                        "未配置大模型 API Key · 点击去配置"
                    },
                    fontSize = 12.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = if (ready) c.textPrimary else c.accentAmber,
                )
            }
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(8.dp))
                    .background(c.surfaceMuted)
                    .clickable {
                        activeJob?.cancel()
                        activeJob = null
                        sessionId = null
                        messages.clear()
                    }
                    .padding(horizontal = 9.dp, vertical = 5.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Icon(Icons.Outlined.AddComment, contentDescription = null, tint = c.textSecondary, modifier = Modifier.size(14.dp))
                Text("新对话", fontSize = 11.sp, fontWeight = FontWeight.Medium, color = c.textSecondary)
            }
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        // Conversation Canvas
        if (messages.isEmpty()) {
            LazyColumn(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                contentPadding = PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                item {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 12.dp, bottom = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Box(
                            modifier = Modifier
                                .size(44.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .background(c.brandSoft),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(Icons.Outlined.AutoAwesome, contentDescription = null, tint = c.brand, modifier = Modifier.size(24.dp))
                        }
                        Text("Eino 买方投研助手", fontSize = 18.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
                        Text(
                            "纯 Go 内嵌运行时 · 支持投研 Skills 渐进加载与远程 MCP",
                            fontSize = 12.sp,
                            color = c.textSecondary,
                        )
                    }
                }

                items(StarterPrompts, key = { it.first }) { (title, prompt) ->
                    FinanceCard(onClick = { sendPrompt(prompt) }) {
                        Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                            Text(title, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                            Text(prompt, fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary)
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                state = listState,
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                contentPadding = PaddingValues(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                items(messages, key = { it.id }) { msg ->
                    if (msg.role == "user") {
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                            Box(
                                modifier = Modifier
                                    .widthIn(max = 290.dp)
                                    .clip(RoundedCornerShape(14.dp, 4.dp, 14.dp, 14.dp))
                                    .background(c.brand)
                                    .padding(horizontal = 13.dp, vertical = 10.dp),
                            ) {
                                Text(msg.content, fontSize = 14.sp, lineHeight = 20.sp, color = Color.White)
                            }
                        }
                    } else {
                        AssistantMessageCard(
                            msg = msg,
                            onOpenSettings = onOpenModelSettings,
                        )
                    }
                }
            }
        }

        // Sleek floating bottom composer
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .padding(horizontal = 12.dp, vertical = 9.dp),
            verticalAlignment = Alignment.Bottom,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Box(
                modifier = Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(20.dp))
                    .background(c.surfaceMuted)
                    .border(0.5.dp, c.border, RoundedCornerShape(20.dp))
                    .padding(horizontal = 14.dp, vertical = 10.dp),
            ) {
                if (inputText.isEmpty()) {
                    Text("问大盘主线、个股估值或复盘推演…", fontSize = 14.sp, color = c.textMuted)
                }
                BasicTextField(
                    value = inputText,
                    onValueChange = { inputText = it },
                    maxLines = 4,
                    textStyle = TextStyle(fontSize = 14.sp, lineHeight = 20.sp, color = c.textPrimary),
                    cursorBrush = SolidColor(c.brand),
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            Box(
                modifier = Modifier
                    .size(40.dp)
                    .clip(CircleShape)
                    .background(
                        when {
                            isStreaming -> c.up
                            inputText.isNotBlank() -> c.brand
                            else -> c.border
                        },
                    )
                    .clickable(enabled = isStreaming || inputText.isNotBlank()) {
                        if (isStreaming) {
                            activeJob?.cancel()
                            activeJob = null
                        } else {
                            sendPrompt(inputText)
                        }
                    },
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = if (isStreaming) Icons.Filled.Stop else Icons.AutoMirrored.Filled.Send,
                    contentDescription = if (isStreaming) "停止" else "发送",
                    tint = Color.White,
                    modifier = Modifier.size(18.dp),
                )
            }
        }
    }
}

@Composable
private fun AssistantMessageCard(
    msg: ChatBubble,
    onOpenSettings: () -> Unit,
) {
    val c = LocalEasyStockColors.current
    var reasoningExpanded by remember(msg.id) { mutableStateOf(false) }

    FinanceCard {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (msg.statusText.isNotBlank()) {
                Row(
                    modifier = Modifier
                        .clip(RoundedCornerShape(8.dp))
                        .background(c.brandSoft)
                        .padding(horizontal = 9.dp, vertical = 5.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (msg.streaming) {
                        CircularProgressIndicator(strokeWidth = 1.8.dp, color = c.brand, modifier = Modifier.size(12.dp))
                    }
                    Text(msg.statusText, fontSize = 11.sp, fontWeight = FontWeight.Medium, color = c.brand)
                }
            }

            if (msg.reasoning.isNotBlank()) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(c.surfaceMuted)
                        .clickable { reasoningExpanded = !reasoningExpanded }
                        .padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = if (msg.streaming && msg.content.isBlank()) "正在深度推理…" else "查看思考过程 (${msg.reasoning.length}字)",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = c.textSecondary,
                        )
                        Icon(
                            imageVector = if (reasoningExpanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                            contentDescription = null,
                            tint = c.textMuted,
                            modifier = Modifier.size(16.dp),
                        )
                    }
                    if (reasoningExpanded) {
                        Text(msg.reasoning, fontSize = 12.sp, lineHeight = 18.sp, color = c.textSecondary)
                    }
                }
            }

            if (msg.content.isNotBlank()) {
                NativeMarkdownText(text = msg.content)
            }

            if (msg.error.isNotBlank()) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(c.upSoft)
                        .padding(10.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Text(msg.error, fontSize = 12.sp, color = c.up, lineHeight = 18.sp)
                    if (msg.error.contains("API Key") || msg.error.contains("模型") || msg.error.contains("配置")) {
                        Box(
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(c.brand)
                                .clickable(onClick = onOpenSettings)
                                .padding(horizontal = 10.dp, vertical = 5.dp),
                        ) {
                            Text("立即配置大模型", fontSize = 11.sp, fontWeight = FontWeight.SemiBold, color = Color.White)
                        }
                    }
                }
            }

            if (!msg.streaming && (msg.model.isNotBlank() || msg.totalTokens > 0)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (msg.model.isNotBlank()) {
                        TagBadge(msg.model, c.surfaceMuted, c.textMuted)
                    }
                    if (msg.totalTokens > 0) {
                        Text(
                            text = "${msg.totalTokens} tokens",
                            fontSize = 10.sp,
                            color = c.textMuted,
                            style = TextStyle(fontFeatureSettings = "tnum"),
                        )
                    }
                }
            }
        }
    }
}

/**
 * Lightweight native Compose Markdown formatter handling headings, bullet points,
 * and bold inline emphasis cleanly without heavy WebView overhead.
 */
@Composable
private fun NativeMarkdownText(text: String) {
    val c = LocalEasyStockColors.current
    val lines = remember(text) { text.lines() }
    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
        lines.forEach { rawLine ->
            val trimmed = rawLine.trim()
            if (trimmed.isEmpty() || trimmed.startsWith("```")) return@forEach
            when {
                trimmed.startsWith("### ") -> Text(
                    text = trimmed.removePrefix("### ").replace("**", ""),
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.textPrimary,
                )
                trimmed.startsWith("## ") -> Text(
                    text = trimmed.removePrefix("## ").replace("**", ""),
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.brand,
                )
                trimmed.startsWith("# ") -> Text(
                    text = trimmed.removePrefix("# ").replace("**", ""),
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                    color = c.textPrimary,
                )
                trimmed.startsWith("- ") || trimmed.startsWith("* ") -> {
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("•", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = c.brand)
                        Text(
                            text = parseInlineBold(trimmed.substring(2), c.textPrimary),
                            fontSize = 13.5.sp,
                            lineHeight = 20.sp,
                            color = c.textPrimary,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
                else -> Text(
                    text = parseInlineBold(trimmed, c.textPrimary),
                    fontSize = 13.5.sp,
                    lineHeight = 21.sp,
                    color = c.textPrimary,
                )
            }
        }
    }
}

private fun parseInlineBold(line: String, color: Color) = buildAnnotatedString {
    val parts = line.split("**")
    parts.forEachIndexed { idx, part ->
        if (idx % 2 == 1) {
            withStyle(SpanStyle(fontWeight = FontWeight.Bold, color = color)) { append(part) }
        } else {
            append(part)
        }
    }
}
