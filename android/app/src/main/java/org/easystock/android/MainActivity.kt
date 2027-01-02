package org.easystock.android

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.LibraryBooks
import androidx.compose.material.icons.automirrored.outlined.LibraryBooks
import androidx.compose.material.icons.filled.AutoAwesome
import androidx.compose.material.icons.filled.CandlestickChart
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.QueryStats
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.CandlestickChart
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.LightMode
import androidx.compose.material.icons.outlined.QueryStats
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import org.easystock.android.ui.screens.AiChatScreen
import org.easystock.android.ui.screens.CockpitScreen
import org.easystock.android.ui.screens.MarketAndMonitorScreen
import org.easystock.android.ui.screens.ResearchHubScreen
import org.easystock.android.ui.screens.ReviewScreen
import org.easystock.android.ui.screens.SettingsScreen
import org.easystock.android.ui.screens.StockDetailScreen
import org.easystock.android.ui.theme.EasyStockTheme
import org.easystock.android.ui.theme.LocalEasyStockColors
import org.easystock.core.scheduler.MarketMonitorForegroundService

class MainActivity : ComponentActivity() {

    private val requestNotificationPermission =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { /* best-effort */ }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val app = application as EasyStockApplication

        applyPrivacyMask(app.preferences.privacyMaskEnabled)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            requestNotificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }

        val initialTab = resolveTabFromIntent(intent)
        setContent {
            var themeMode by remember { mutableStateOf(app.preferences.themeMode) }

            EasyStockTheme(themeMode = themeMode) {
                SyncSystemBarContrast()
                EasyStockMainShell(
                    app = app,
                    initialTab = initialTab,
                    themeMode = themeMode,
                    onChangeThemeMode = { next ->
                        themeMode = next
                        app.preferences.themeMode = next
                    },
                    onApplyPrivacyMask = { enabled ->
                        app.preferences.privacyMaskEnabled = enabled
                        applyPrivacyMask(enabled)
                    },
                )
            }
        }
    }

    private fun applyPrivacyMask(enabled: Boolean) {
        if (enabled) {
            window.setFlags(WindowManager.LayoutParams.FLAG_SECURE, WindowManager.LayoutParams.FLAG_SECURE)
        } else {
            window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
        }
    }

    private fun resolveTabFromIntent(intent: Intent?): Int {
        val explicit = intent?.getIntExtra(EXTRA_INITIAL_TAB, -1) ?: -1
        if (explicit in 0..4) return explicit
        return when (intent?.data?.host) {
            "monitor" -> TAB_MARKET
            "research", "portfolio" -> TAB_RESEARCH
            "reviews" -> TAB_REVIEWS
            "ai" -> TAB_AI
            else -> TAB_COCKPIT
        }
    }

    companion object {
        const val EXTRA_INITIAL_TAB = "initial_tab"
        const val TAB_COCKPIT = 0
        const val TAB_MARKET = 1
        const val TAB_RESEARCH = 2
        const val TAB_REVIEWS = 3
        const val TAB_AI = 4
    }
}

@Composable
private fun SyncSystemBarContrast() {
    val c = LocalEasyStockColors.current
    val view = LocalView.current
    SideEffect {
        val window = (view.context as? Activity)?.window ?: return@SideEffect
        val controller = WindowCompat.getInsetsController(window, view)
        controller.isAppearanceLightStatusBars = !c.isDark
        controller.isAppearanceLightNavigationBars = !c.isDark
    }
}

private data class BottomNavSpec(
    val index: Int,
    val label: String,
    val selectedIcon: ImageVector,
    val unselectedIcon: ImageVector,
)

@Composable
private fun EasyStockMainShell(
    app: EasyStockApplication,
    initialTab: Int,
    themeMode: String,
    onChangeThemeMode: (String) -> Unit,
    onApplyPrivacyMask: (Boolean) -> Unit,
) {
    val c = LocalEasyStockColors.current
    val endpoint by app.backendManager.endpoint.collectAsState()
    val startupError by app.backendManager.startupError.collectAsState()

    var currentTab by remember { mutableIntStateOf(initialTab) }
    var marketSubTab by remember { mutableIntStateOf(1) }
    var resonanceSymbol by remember { mutableStateOf("000300.SH") }
    var showSettings by remember { mutableStateOf(false) }
    var selectedStock by remember { mutableStateOf<Pair<String, String>?>(null) }

    var pendingAiPrompt by remember { mutableStateOf<String?>(null) }
    var pendingAiAnalysisId by remember { mutableStateOf<String?>(null) }

    var monitorRunning by remember { mutableStateOf(app.preferences.tradingHoursMonitorEnabled) }
    var privacyMask by remember { mutableStateOf(app.preferences.privacyMaskEnabled) }

    BackHandler(enabled = selectedStock != null || showSettings || currentTab != MainActivity.TAB_COCKPIT) {
        when {
            selectedStock != null -> selectedStock = null
            showSettings -> showSettings = false
            else -> currentTab = MainActivity.TAB_COCKPIT
        }
    }

    // Full-Screen Stock Detail Route
    selectedStock?.let { (symbol, name) ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.surface)
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            StockDetailScreen(
                symbol = symbol,
                initialName = name,
                apiClient = app.apiClient,
                algoClient = app.algoClient,
                onBack = { selectedStock = null },
                onOpenResonance = { sym ->
                    selectedStock = null
                    resonanceSymbol = sym
                    marketSubTab = 2
                    currentTab = MainActivity.TAB_MARKET
                },
                onAskAI = { prompt, analysisId ->
                    selectedStock = null
                    pendingAiPrompt = prompt
                    pendingAiAnalysisId = analysisId
                    currentTab = MainActivity.TAB_AI
                },
            )
        }
        return
    }

    // Full-Screen Native Settings Route
    if (showSettings) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(c.surface)
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            SettingsScreen(
                backendManager = app.backendManager,
                apiClient = app.apiClient,
                algoClient = app.algoClient,
                reviewBridge = app.bridgeServer.reviewBridge,
                themeMode = themeMode,
                privacyMask = privacyMask,
                onChangeThemeMode = onChangeThemeMode,
                onTogglePrivacyMask = {
                    privacyMask = it
                    onApplyPrivacyMask(it)
                },
                onRestartLocalEngine = { app.startEmbeddedStack() },
                onBack = { showSettings = false },
            )
        }
        return
    }

    val tabs = remember {
        listOf(
            BottomNavSpec(MainActivity.TAB_COCKPIT, "首页", Icons.Filled.Home, Icons.Outlined.Home),
            BottomNavSpec(MainActivity.TAB_MARKET, "行情", Icons.Filled.CandlestickChart, Icons.Outlined.CandlestickChart),
            BottomNavSpec(MainActivity.TAB_RESEARCH, "研究", Icons.Filled.QueryStats, Icons.Outlined.QueryStats),
            BottomNavSpec(MainActivity.TAB_REVIEWS, "复盘", Icons.AutoMirrored.Filled.LibraryBooks, Icons.AutoMirrored.Outlined.LibraryBooks),
            BottomNavSpec(MainActivity.TAB_AI, "AI", Icons.Filled.AutoAwesome, Icons.Outlined.AutoAwesome),
        )
    }

    val headerTitle = when (currentTab) {
        MainActivity.TAB_COCKPIT -> "easy-stock"
        MainActivity.TAB_MARKET -> "行情看盘"
        MainActivity.TAB_RESEARCH -> "买方研究"
        MainActivity.TAB_REVIEWS -> "大V 复盘与心法"
        else -> "AI 投研助手"
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(c.canvas),
    ) {
        // Compact sleek native top bar
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .statusBarsPadding(),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp)
                    .padding(horizontal = 14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (currentTab == MainActivity.TAB_COCKPIT) {
                        Box(
                            modifier = Modifier
                                .size(24.dp)
                                .clip(RoundedCornerShape(6.dp))
                                .background(c.brand),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text("ES", fontSize = 11.sp, fontWeight = FontWeight.ExtraBold, color = Color.White)
                        }
                    }
                    Text(
                        text = headerTitle,
                        fontSize = 17.sp,
                        fontWeight = FontWeight.Bold,
                        color = c.textPrimary,
                    )
                }

                Row(verticalAlignment = Alignment.CenterVertically) {
                    IconButton(
                        onClick = { onChangeThemeMode(if (c.isDark) "light" else "dark") },
                        modifier = Modifier.size(36.dp),
                    ) {
                        Icon(
                            imageVector = if (c.isDark) Icons.Outlined.LightMode else Icons.Outlined.DarkMode,
                            contentDescription = "切换浅色/暗夜主题",
                            tint = c.textSecondary,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                    IconButton(
                        onClick = { showSettings = true },
                        modifier = Modifier.size(36.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.Settings,
                            contentDescription = "设置",
                            tint = c.textSecondary,
                            modifier = Modifier.size(20.dp),
                        )
                    }
                }
            }
            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
        }

        // Main Screen Content
        Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
            when (currentTab) {
                MainActivity.TAB_COCKPIT -> CockpitScreen(
                    endpoint = endpoint,
                    startupError = startupError,
                    apiClient = app.apiClient,
                    algoClient = app.algoClient,
                    monitorRunning = monitorRunning,
                    onToggleMonitor = { enabled ->
                        monitorRunning = enabled
                        app.preferences.tradingHoursMonitorEnabled = enabled
                        if (enabled) MarketMonitorForegroundService.startMonitoring(app)
                        else MarketMonitorForegroundService.stopMonitoring(app)
                    },
                    onOpenSearch = { currentTab = MainActivity.TAB_RESEARCH },
                    onOpenMarketSubTab = { sub ->
                        marketSubTab = sub
                        currentTab = MainActivity.TAB_MARKET
                    },
                    onOpenReviews = { currentTab = MainActivity.TAB_REVIEWS },
                    onOpenAI = { prompt ->
                        pendingAiPrompt = prompt
                        pendingAiAnalysisId = null
                        currentTab = MainActivity.TAB_AI
                    },
                    onOpenSettings = { showSettings = true },
                    onSelectStock = { symbol, name -> selectedStock = symbol to name },
                )

                MainActivity.TAB_MARKET -> MarketAndMonitorScreen(
                    endpoint = endpoint,
                    apiClient = app.apiClient,
                    algoClient = app.algoClient,
                    initialSubTab = marketSubTab,
                    resonanceInitialSymbol = resonanceSymbol,
                    onOpenSearch = { currentTab = MainActivity.TAB_RESEARCH },
                    onSelectStock = { symbol, name -> selectedStock = symbol to name },
                )

                MainActivity.TAB_RESEARCH -> ResearchHubScreen(
                    endpoint = endpoint,
                    apiClient = app.apiClient,
                    algoClient = app.algoClient,
                    onSelectStock = { symbol, name -> selectedStock = symbol to name },
                )

                MainActivity.TAB_REVIEWS -> ReviewScreen(
                    endpoint = endpoint,
                    apiClient = app.apiClient,
                    algoClient = app.algoClient,
                )

                else -> AiChatScreen(
                    endpoint = endpoint,
                    apiClient = app.apiClient,
                    aiChatClient = app.aiChatClient,
                    pendingPrompt = pendingAiPrompt,
                    pendingAnalysisId = pendingAiAnalysisId,
                    onConsumePendingPrompt = {
                        pendingAiPrompt = null
                        pendingAiAnalysisId = null
                    },
                    onOpenModelSettings = { showSettings = true },
                )
            }
        }

        // Sleek institutional 5-tab bottom bar (zero Material purple indicator pills)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .background(c.surface)
                .navigationBarsPadding(),
        ) {
            HorizontalDivider(thickness = 0.5.dp, color = c.divider)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(56.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                tabs.forEach { tab ->
                    val active = currentTab == tab.index
                    val tint = if (active) c.brand else c.textMuted
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null,
                            ) { currentTab = tab.index }
                            .padding(vertical = 6.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        Icon(
                            imageVector = if (active) tab.selectedIcon else tab.unselectedIcon,
                            contentDescription = tab.label,
                            tint = tint,
                            modifier = Modifier.size(22.dp),
                        )
                        Text(
                            text = tab.label,
                            fontSize = 10.sp,
                            fontWeight = if (active) FontWeight.Bold else FontWeight.Medium,
                            color = tint,
                        )
                    }
                }
            }
        }
    }
}
