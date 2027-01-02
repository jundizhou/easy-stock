package org.easystock.android.ui.screens

import android.content.Intent
import android.os.Build
import android.provider.Settings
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
import org.easystock.android.ReviewLoginActivity
import org.easystock.android.ui.components.FinanceCard
import org.easystock.android.ui.components.SectionHeader
import org.easystock.android.ui.components.TagBadge
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.backend.AgentMcpItem
import org.easystock.core.backend.AgentSkillItem
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.ConnectionMode
import org.easystock.core.backend.EmbeddedBackendManager
import org.easystock.core.backend.TokenUsageSnapshot
import org.easystock.core.bridges.ReviewWebViewBridge

private data class ProviderPreset(
    val id: String,
    val label: String,
    val baseUrl: String,
    val model: String,
    val apiMode: String,
)

private val ProviderPresets = listOf(
    ProviderPreset("deepseek", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat", "chat_completions"),
    ProviderPreset("kimi", "Kimi", "https://api.moonshot.cn/v1", "kimi-k2-0905-preview", "chat_completions"),
    ProviderPreset("glm", "智谱 GLM", "https://open.bigmodel.cn/api/paas/v4", "glm-4.5", "chat_completions"),
    ProviderPreset("qwen", "通义百炼", "https://dashscope.aliyuncs.com/compatible-mode/v1", "qwen3-max", "chat_completions"),
    ProviderPreset("openai", "OpenAI", "https://api.openai.com/v1", "gpt-5.2", "codex_responses"),
    ProviderPreset("anthropic", "Anthropic", "https://api.anthropic.com", "claude-sonnet-4-5", "anthropic_messages"),
    ProviderPreset("custom", "自定义", "", "", "chat_completions"),
)

@Composable
fun SettingsScreen(
    backendManager: EmbeddedBackendManager,
    apiClient: BackendApiClient,
    algoClient: AlgorithmApiClient,
    reviewBridge: ReviewWebViewBridge,
    themeMode: String,
    privacyMask: Boolean,
    onChangeThemeMode: (String) -> Unit,
    onTogglePrivacyMask: (Boolean) -> Unit,
    onRestartLocalEngine: () -> Unit,
    onBack: () -> Unit,
) {
    val c = LocalEasyStockColors.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val prefs = backendManager.preferences

    var mode by remember { mutableStateOf(prefs.connectionMode) }
    var companionUrl by remember { mutableStateOf(prefs.companionUrl) }
    var companionToken by remember { mutableStateOf(prefs.companionToken) }

    // LLM Settings State
    var provider by remember { mutableStateOf("deepseek") }
    var baseUrl by remember { mutableStateOf("https://api.deepseek.com/v1") }
    var model by remember { mutableStateOf("deepseek-chat") }
    var apiMode by remember { mutableStateOf("chat_completions") }
    var apiKeyInput by remember { mutableStateOf("") }
    var apiKeyMasked by remember { mutableStateOf("") }
    var apiKeyConfigured by remember { mutableStateOf(false) }
    var showApiKey by remember { mutableStateOf(false) }
    var llmBusy by remember { mutableStateOf(false) }
    var llmStatusMsg by remember { mutableStateOf<String?>(null) }
    var discoveredModels by remember { mutableStateOf<List<String>>(emptyList()) }
    var tokenUsage by remember { mutableStateOf<TokenUsageSnapshot?>(null) }

    // Skills & MCP State
    var reasoningEffort by remember { mutableStateOf("default") }
    var reasoningOptions by remember { mutableStateOf<List<Pair<String, String>>>(emptyList()) }
    var skills by remember { mutableStateOf<List<AgentSkillItem>>(emptyList()) }
    var mcpServers by remember { mutableStateOf<List<AgentMcpItem>>(emptyList()) }
    var showAddMcpDialog by remember { mutableStateOf(false) }
    var newMcpName by remember { mutableStateOf("") }
    var newMcpUrl by remember { mutableStateOf("") }
    var extNotice by remember { mutableStateOf<String?>(null) }

    var generalNotice by remember { mutableStateOf<String?>(null) }

    LaunchedEffect(Unit) {
        apiClient.fetchLLMSettings().onSuccess { snap ->
            val p = snap.provider.ifBlank { "deepseek" }
            val matchedPreset = ProviderPresets.firstOrNull { it.id.equals(p, ignoreCase = true) }
            provider = p
            baseUrl = snap.baseUrl.ifBlank { matchedPreset?.baseUrl.orEmpty() }
            model = snap.model.ifBlank { matchedPreset?.model.orEmpty() }
            apiMode = snap.apiMode.ifBlank { matchedPreset?.apiMode ?: "auto" }
            apiKeyConfigured = snap.apiKeyConfigured
            apiKeyMasked = snap.apiKeyMasked
        }
        apiClient.fetchAgentExtensions().onSuccess { ext ->
            reasoningEffort = ext.reasoningEffort
            reasoningOptions = ext.reasoningOptions
            skills = ext.skills
            mcpServers = ext.mcpServers
        }
        algoClient.fetchTokenUsageSummary().onSuccess { tokenUsage = it }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(c.canvas),
    ) {
        // Native sub-screen header
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .padding(horizontal = 6.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(onClick = onBack) {
                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "返回", tint = c.textPrimary)
            }
            Text("设置与引擎配置", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary)
        }
        HorizontalDivider(thickness = 0.5.dp, color = c.divider)

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 1. Theme & Privacy
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(title = "外观与隐私")
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            listOf("system" to "跟随系统", "light" to "浅色投研", "dark" to "暗夜看盘").forEach { (key, label) ->
                                val active = themeMode == key
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (active) c.brandSoft else c.surfaceMuted)
                                        .border(0.5.dp, if (active) c.brand else c.border, RoundedCornerShape(8.dp))
                                        .clickable { onChangeThemeMode(key) }
                                        .padding(vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        fontSize = 12.sp,
                                        fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                        color = if (active) c.brand else c.textSecondary,
                                    )
                                }
                            }
                        }
                        HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text("防截屏隐私保护", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                Text("开启 FLAG_SECURE 保护持仓与个人数据", fontSize = 11.sp, color = c.textMuted)
                            }
                            Switch(
                                checked = privacyMask,
                                onCheckedChange = onTogglePrivacyMask,
                                modifier = Modifier.scale(0.85f),
                                colors = SwitchDefaults.colors(
                                    checkedThumbColor = Color.White,
                                    checkedTrackColor = c.brand,
                                    uncheckedThumbColor = c.textMuted,
                                    uncheckedTrackColor = c.surfaceMuted,
                                    uncheckedBorderColor = c.border,
                                ),
                            )
                        }
                    }
                }
            }

            // 2. Native LLM & CloudWeGo Eino Configuration
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            SectionHeader(title = "大模型与 Eino 引擎", modifier = Modifier.weight(1f))
                            TagBadge(
                                text = if (apiKeyConfigured) "已配置 Key" else "未配置",
                                backgroundColor = if (apiKeyConfigured) c.accentJadeSoft else c.accentAmberSoft,
                                contentColor = if (apiKeyConfigured) c.accentJade else c.accentAmber,
                            )
                        }

                        // Provider preset strip
                        LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            items(ProviderPresets, key = { it.id }) { preset ->
                                val active = provider.equals(preset.id, ignoreCase = true)
                                Box(
                                    modifier = Modifier
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (active) c.brand else c.surfaceMuted)
                                        .clickable {
                                            provider = preset.id
                                            if (preset.baseUrl.isNotBlank()) baseUrl = preset.baseUrl
                                            if (preset.model.isNotBlank()) model = preset.model
                                            apiMode = preset.apiMode
                                        }
                                        .padding(horizontal = 10.dp, vertical = 6.dp),
                                ) {
                                    Text(
                                        text = preset.label,
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (active) Color.White else c.textSecondary,
                                    )
                                }
                            }
                        }

                        OutlinedTextField(
                            value = baseUrl,
                            onValueChange = { baseUrl = it },
                            modifier = Modifier.fillMaxWidth(),
                            singleLine = true,
                            label = { Text("API Base URL", fontSize = 12.sp) },
                        )
                        OutlinedTextField(
                            value = model,
                            onValueChange = { model = it },
                            modifier = Modifier.fillMaxWidth(),
                            singleLine = true,
                            label = { Text("模型名称 (Model)", fontSize = 12.sp) },
                        )

                        // Wire protocol selector
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                            listOf(
                                "auto" to "自动",
                                "chat_completions" to "Chat API",
                                "codex_responses" to "Responses",
                                "anthropic_messages" to "Anthropic",
                            ).forEach { (key, label) ->
                                val active = apiMode == key
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(7.dp))
                                        .background(if (active) c.brandSoft else c.surfaceMuted)
                                        .clickable { apiMode = key }
                                        .padding(vertical = 7.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        fontSize = 11.sp,
                                        fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                        color = if (active) c.brand else c.textSecondary,
                                    )
                                }
                            }
                        }

                        OutlinedTextField(
                            value = apiKeyInput,
                            onValueChange = { apiKeyInput = it },
                            modifier = Modifier.fillMaxWidth(),
                            singleLine = true,
                            label = { Text(if (apiKeyConfigured) "API Key（留空保持 $apiKeyMasked）" else "API Key", fontSize = 12.sp) },
                            visualTransformation = if (showApiKey) VisualTransformation.None else PasswordVisualTransformation(),
                            trailingIcon = {
                                IconButton(onClick = { showApiKey = !showApiKey }) {
                                    Icon(
                                        imageVector = if (showApiKey) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                        contentDescription = "显示密钥",
                                        tint = c.textMuted,
                                    )
                                }
                            },
                        )

                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            Button(
                                modifier = Modifier.weight(1f),
                                enabled = !llmBusy && baseUrl.isNotBlank() && model.isNotBlank(),
                                shape = RoundedCornerShape(9.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                                onClick = {
                                    scope.launch {
                                        llmBusy = true
                                        llmStatusMsg = "正在保存配置…"
                                        apiClient.saveLLMSettings(
                                            runtime = "eino",
                                            provider = provider,
                                            baseUrl = baseUrl,
                                            model = model,
                                            apiMode = apiMode,
                                            apiKey = apiKeyInput.takeIf { it.isNotBlank() },
                                        ).onSuccess {
                                            if (apiKeyInput.isNotBlank()) {
                                                apiKeyConfigured = true
                                                apiKeyInput = ""
                                            }
                                            llmStatusMsg = "配置已保存，已激活 Eino 纯 Go 运行时"
                                        }.onFailure {
                                            llmStatusMsg = "保存失败：${it.message}"
                                        }
                                        llmBusy = false
                                    }
                                },
                            ) {
                                Text("保存配置", fontWeight = FontWeight.SemiBold)
                            }
                            OutlinedButton(
                                modifier = Modifier.weight(1f),
                                enabled = !llmBusy,
                                shape = RoundedCornerShape(9.dp),
                                onClick = {
                                    scope.launch {
                                        llmBusy = true
                                        llmStatusMsg = "正在探测连通性…"
                                        apiClient.testLLMConnection()
                                            .onSuccess { llmStatusMsg = it }
                                            .onFailure { llmStatusMsg = "测试失败：${it.message}" }
                                        llmBusy = false
                                    }
                                },
                            ) {
                                if (llmBusy) {
                                    CircularProgressIndicator(strokeWidth = 2.dp, modifier = Modifier.size(14.dp), color = c.brand)
                                    Spacer(Modifier.width(6.dp))
                                }
                                Text("测试连接", color = c.brand, fontWeight = FontWeight.SemiBold)
                            }
                        }

                        OutlinedButton(
                            modifier = Modifier.fillMaxWidth(),
                            enabled = !llmBusy && baseUrl.isNotBlank(),
                            shape = RoundedCornerShape(9.dp),
                            onClick = {
                                scope.launch {
                                    llmBusy = true
                                    llmStatusMsg = "正在从服务商拉取可用模型列表…"
                                    algoClient.fetchProviderModels(provider, baseUrl, apiMode, apiKeyInput.takeIf { it.isNotBlank() })
                                        .onSuccess { list ->
                                            discoveredModels = list
                                            llmStatusMsg = if (list.isEmpty()) "未返回模型列表" else "已发现 ${list.size} 个可用模型，点击即可选择"
                                        }
                                        .onFailure { llmStatusMsg = "拉取模型失败：${it.message}" }
                                    llmBusy = false
                                }
                            },
                        ) {
                            Text("一键拉取服务商可用模型列表", fontSize = 12.sp, color = c.textPrimary)
                        }

                        if (discoveredModels.isNotEmpty()) {
                            LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                items(discoveredModels, key = { it }) { m ->
                                    val selected = model == m
                                    Box(
                                        modifier = Modifier
                                            .clip(RoundedCornerShape(7.dp))
                                            .background(if (selected) c.brandSoft else c.surfaceMuted)
                                            .clickable { model = m }
                                            .padding(horizontal = 9.dp, vertical = 5.dp),
                                    ) {
                                        Text(m, fontSize = 11.sp, fontWeight = if (selected) FontWeight.Bold else FontWeight.Normal, color = if (selected) c.brand else c.textSecondary)
                                    }
                                }
                            }
                        }

                        llmStatusMsg?.let { msg ->
                            Text(msg, fontSize = 12.sp, color = if (msg.contains("失败")) c.up else c.accentJade)
                        }
                    }
                }
            }

            // 3. Skills & Remote HTTP/SSE MCP
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(
                            title = "Skills 与远程 MCP",
                            subtitle = "Eino 工具生态",
                            actionLabel = "+ 添加 MCP",
                            onAction = { showAddMcpDialog = true },
                        )

                        if (reasoningOptions.isNotEmpty()) {
                            Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
                                Text("思考深度 (Reasoning Effort)", fontSize = 12.sp, color = c.textSecondary)
                                LazyRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    items(reasoningOptions, key = { it.first }) { (value, label) ->
                                        val active = reasoningEffort == value
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(7.dp))
                                                .background(if (active) c.brandSoft else c.surfaceMuted)
                                                .clickable { reasoningEffort = value }
                                                .padding(horizontal = 10.dp, vertical = 6.dp),
                                        ) {
                                            Text(
                                                text = label,
                                                fontSize = 11.sp,
                                                fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                                color = if (active) c.brand else c.textSecondary,
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        if (skills.isNotEmpty()) {
                            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            Text("投研 Skills (${skills.count { it.enabled }}/${skills.size})", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                            skills.forEachIndexed { idx, skill ->
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(skill.name, fontSize = 13.sp, fontWeight = FontWeight.Medium, color = c.textPrimary)
                                        if (skill.description.isNotBlank()) {
                                            Text(skill.description, fontSize = 11.sp, color = c.textMuted, maxLines = 1)
                                        }
                                    }
                                    Switch(
                                        checked = skill.enabled,
                                        onCheckedChange = { checked ->
                                            skills = skills.toMutableList().also { it[idx] = skill.copy(enabled = checked) }
                                        },
                                        modifier = Modifier.scale(0.8f),
                                        colors = SwitchDefaults.colors(
                                    checkedThumbColor = Color.White,
                                    checkedTrackColor = c.brand,
                                    uncheckedThumbColor = c.textMuted,
                                    uncheckedTrackColor = c.surfaceMuted,
                                    uncheckedBorderColor = c.border,
                                ),
                                    )
                                }
                            }
                        }

                        if (mcpServers.isNotEmpty()) {
                            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            Text("远程 MCP 服务器", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                            mcpServers.forEachIndexed { idx, mcp ->
                                Row(
                                    modifier = Modifier.fillMaxWidth(),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically,
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Row(horizontalArrangement = Arrangement.spacedBy(5.dp), verticalAlignment = Alignment.CenterVertically) {
                                            Text(mcp.name, fontSize = 13.sp, fontWeight = FontWeight.Medium, color = c.textPrimary)
                                            TagBadge(mcp.transport.uppercase(), c.surfaceMuted, c.textMuted)
                                        }
                                        if (mcp.url.isNotBlank()) {
                                            Text(mcp.url, fontSize = 11.sp, color = c.textMuted, maxLines = 1)
                                        }
                                    }
                                    Switch(
                                        checked = mcp.enabled,
                                        onCheckedChange = { checked ->
                                            mcpServers = mcpServers.toMutableList().also { it[idx] = mcp.copy(enabled = checked) }
                                        },
                                        modifier = Modifier.scale(0.8f),
                                        colors = SwitchDefaults.colors(
                                    checkedThumbColor = Color.White,
                                    checkedTrackColor = c.brand,
                                    uncheckedThumbColor = c.textMuted,
                                    uncheckedTrackColor = c.surfaceMuted,
                                    uncheckedBorderColor = c.border,
                                ),
                                    )
                                }
                            }
                        }

                        if (skills.isNotEmpty() || mcpServers.isNotEmpty() || reasoningOptions.isNotEmpty()) {
                            OutlinedButton(
                                modifier = Modifier.fillMaxWidth(),
                                shape = RoundedCornerShape(9.dp),
                                onClick = {
                                    scope.launch {
                                        apiClient.saveAgentExtensions(reasoningEffort, skills, mcpServers)
                                            .onSuccess { extNotice = "Skills 与 MCP 配置已生效" }
                                            .onFailure { extNotice = "保存失败：${it.message}" }
                                    }
                                },
                            ) {
                                Text("保存 Skills / MCP 开关", color = c.brand, fontWeight = FontWeight.SemiBold)
                            }
                        }

                        extNotice?.let { msg ->
                            Text(msg, fontSize = 12.sp, color = if (msg.contains("失败")) c.up else c.accentJade)
                        }
                    }
                }
            }

            // 3b. AI Token Usage Audit
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        SectionHeader(title = "AI Token 用量统计", subtitle = "本地全模块审计")
                        val usage = tokenUsage
                        if (usage == null || usage.totalTokens == 0) {
                            Text("尚无 AI Token 消耗记录。使用 Eino 问答、个股研究、总控台巡查或持仓调仓优化后自动按模块汇总。", fontSize = 12.sp, color = c.textMuted, lineHeight = 17.sp)
                        } else {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Column {
                                    Text("总消耗", fontSize = 11.sp, color = c.textMuted)
                                    Text("${usage.totalTokens}", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.brand)
                                }
                                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                    Text("输入 Prompt", fontSize = 11.sp, color = c.textMuted)
                                    Text("${usage.totalPrompt}", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                }
                                Column(horizontalAlignment = Alignment.End) {
                                    Text("输出 Completion", fontSize = 11.sp, color = c.textMuted)
                                    Text("${usage.totalCompletion}", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = c.accentJade)
                                }
                            }
                            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
                            usage.byModule.take(6).forEach { r ->
                                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                    Text("${r.module} (${r.model.ifBlank { "default" }})", fontSize = 12.sp, color = c.textSecondary)
                                    Text("${r.totalTokens} tok", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = c.textPrimary)
                                }
                            }
                        }
                    }
                }
            }

            // 4. Local Embedded vs Desktop Companion Mode
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(title = "后端运行模式")
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            listOf(
                                ConnectionMode.LOCAL_EMBEDDED to "手机本地独立 (推荐)",
                                ConnectionMode.DESKTOP_COMPANION to "桌面伴侣模式",
                            ).forEach { (m, label) ->
                                val active = mode == m
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (active) c.brandSoft else c.surfaceMuted)
                                        .border(0.5.dp, if (active) c.brand else c.border, RoundedCornerShape(8.dp))
                                        .clickable {
                                            mode = m
                                            if (m == ConnectionMode.LOCAL_EMBEDDED) {
                                                prefs.connectionMode = ConnectionMode.LOCAL_EMBEDDED
                                                onRestartLocalEngine()
                                                generalNotice = "已切换为本地独立引擎（Go + Eino）"
                                            }
                                        }
                                        .padding(vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = label,
                                        fontSize = 12.sp,
                                        fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                                        color = if (active) c.brand else c.textSecondary,
                                    )
                                }
                            }
                        }

                        if (mode == ConnectionMode.DESKTOP_COMPANION) {
                            OutlinedTextField(
                                value = companionUrl,
                                onValueChange = { companionUrl = it },
                                modifier = Modifier.fillMaxWidth(),
                                singleLine = true,
                                label = { Text("桌面端 / 局域网地址", fontSize = 12.sp) },
                                placeholder = { Text("http://192.168.1.100:20081") },
                            )
                            OutlinedTextField(
                                value = companionToken,
                                onValueChange = { companionToken = it },
                                modifier = Modifier.fillMaxWidth(),
                                singleLine = true,
                                label = { Text("访问 Token", fontSize = 12.sp) },
                            )
                            Button(
                                modifier = Modifier.fillMaxWidth(),
                                enabled = companionUrl.isNotBlank(),
                                shape = RoundedCornerShape(9.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = c.brand),
                                onClick = {
                                    scope.launch {
                                        backendManager.switchToCompanion(companionUrl, companionToken)
                                        generalNotice = "已切换到桌面伴侣：$companionUrl"
                                    }
                                },
                            ) {
                                Text("保存并连接桌面版", fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }
                }
            }

            // 5. Platform Logins & Local Maintenance
            item {
                FinanceCard {
                    Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        SectionHeader(title = "大V 平台登录与数据维护")
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            listOf("xueqiu" to "雪球", "taoguba" to "淘股吧", "x" to "X").forEach { (src, label) ->
                                val ok = reviewBridge.hasLoginCookies(src)
                                Box(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(if (ok) c.accentJadeSoft else c.surfaceMuted)
                                        .border(0.5.dp, if (ok) c.accentJade else c.border, RoundedCornerShape(8.dp))
                                        .clickable {
                                            context.startActivity(ReviewLoginActivity.createIntent(context, src))
                                        }
                                        .padding(vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Text(
                                        text = if (ok) "$label · 已授权" else "$label 登录",
                                        fontSize = 12.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        color = if (ok) c.accentJade else c.textPrimary,
                                    )
                                }
                            }
                        }

                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                            OutlinedButton(
                                modifier = Modifier.weight(1f),
                                shape = RoundedCornerShape(9.dp),
                                onClick = {
                                    scope.launch {
                                        backendManager.exportBackupArchive()
                                            .onSuccess { generalNotice = "本地备份已导出：${it.name}" }
                                            .onFailure { generalNotice = "备份失败：${it.message}" }
                                    }
                                },
                            ) {
                                Text("导出备份 ZIP", fontSize = 12.sp, color = c.textPrimary)
                            }
                            OutlinedButton(
                                modifier = Modifier.weight(1f),
                                shape = RoundedCornerShape(9.dp),
                                onClick = {
                                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                                        runCatching {
                                            context.startActivity(
                                                Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS).apply {
                                                    flags = Intent.FLAG_ACTIVITY_NEW_TASK
                                                },
                                            )
                                        }
                                    }
                                },
                            ) {
                                Text("电池保活白名单", fontSize = 12.sp, color = c.textPrimary)
                            }
                        }

                        generalNotice?.let { msg ->
                            Text(msg, fontSize = 12.sp, color = c.brand)
                        }

                        Text(
                            text = "合规提示：easy-stock 为开源本地投研与复盘工具，不连接任何实盘交易接口，不构成投资建议。",
                            fontSize = 11.sp,
                            color = c.textMuted,
                            lineHeight = 16.sp,
                        )
                    }
                }
            }
        }
    }

    if (showAddMcpDialog) {
        AlertDialog(
            onDismissRequest = { showAddMcpDialog = false },
            containerColor = c.surface,
            title = { Text("添加远程 HTTP MCP", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = c.textPrimary) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("安卓本地 Eino 原生支持 Streamable HTTP / SSE 远程 MCP 服务。", fontSize = 12.sp, color = c.textSecondary)
                    OutlinedTextField(
                        value = newMcpName,
                        onValueChange = { newMcpName = it },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("服务名称", fontSize = 12.sp) },
                        placeholder = { Text("my-research-mcp") },
                    )
                    OutlinedTextField(
                        value = newMcpUrl,
                        onValueChange = { newMcpUrl = it },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        label = { Text("Endpoint URL", fontSize = 12.sp) },
                        placeholder = { Text("https://example.com/mcp") },
                    )
                }
            },
            confirmButton = {
                TextButton(
                    enabled = newMcpName.isNotBlank() && newMcpUrl.isNotBlank(),
                    onClick = {
                        mcpServers = mcpServers + AgentMcpItem(
                            name = newMcpName.trim(),
                            transport = "http",
                            url = newMcpUrl.trim(),
                            enabled = true,
                        )
                        newMcpName = ""
                        newMcpUrl = ""
                        showAddMcpDialog = false
                        extNotice = "已添加到列表，请点击「保存 Skills / MCP 开关」生效"
                    },
                ) {
                    Text("添加", color = c.brand, fontWeight = FontWeight.Bold)
                }
            },
            dismissButton = {
                TextButton(onClick = { showAddMcpDialog = false }) {
                    Text("取消", color = c.textSecondary)
                }
            },
        )
    }
}
