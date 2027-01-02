package org.easystock.android

import android.app.Application
import android.net.ConnectivityManager
import android.net.Network
import android.util.Log
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import org.easystock.core.backend.AlgorithmApiClient
import org.easystock.core.backend.BackendApiClient
import org.easystock.core.backend.EmbeddedBackendManager
import org.easystock.core.backend.MobileStartConfig
import org.easystock.core.backend.NativeAiChatClient
import org.easystock.core.backend.NativeHostListener
import org.easystock.core.backend.SecurePreferences
import org.easystock.core.bridges.LocalBridgeServer
import org.easystock.core.scheduler.MarketMonitorForegroundService
import org.easystock.core.scheduler.NotificationChannels
import org.easystock.core.scheduler.ScheduledResearchWorker
import java.io.File

class EasyStockApplication : Application() {

    val appScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    lateinit var preferences: SecurePreferences
        private set
    lateinit var bridgeServer: LocalBridgeServer
        private set
    lateinit var backendManager: EmbeddedBackendManager
        private set
    lateinit var apiClient: BackendApiClient
        private set
    lateinit var algoClient: AlgorithmApiClient
        private set
    lateinit var aiChatClient: NativeAiChatClient
        private set

    override fun onCreate() {
        super.onCreate()
        NotificationChannels.ensureCreated(this)

        preferences = SecurePreferences(this)
        bridgeServer = LocalBridgeServer(this)
        backendManager = EmbeddedBackendManager(this, preferences)
        apiClient = BackendApiClient { backendManager.endpoint.value }
        algoClient = AlgorithmApiClient(apiClient)
        aiChatClient = NativeAiChatClient { backendManager.endpoint.value }
        MarketMonitorForegroundService.backendProvider = { backendManager }

        registerNetworkHandoverCallback()
        startEmbeddedStack()
        ScheduledResearchWorker.scheduleDefaultPeriodicJobs(this)
    }

    fun startEmbeddedStack() {
        appScope.launch {
            val bridges = bridgeServer.start()
            val dataDir = File(filesDir, "easy-stock-data").apply { mkdirs() }.absolutePath
            val config = MobileStartConfig(
                dataDir = dataDir,
                appVersion = "${BuildConfig.VERSION_NAME}-android",
                defaultRuntime = "eino",
                enableContinuousSchedulers = false,
                eastmoneyPush2BridgeUrl = bridges.baseUrl,
                eastmoneyPush2BridgeToken = bridges.token,
                eastmoneySessionBridgeUrl = bridges.baseUrl,
                eastmoneySessionBridgeToken = bridges.token,
                xueqiuBridgeUrl = bridges.baseUrl,
                xueqiuBridgeToken = bridges.token,
                taogubaBridgeUrl = bridges.baseUrl,
                taogubaBridgeToken = bridges.token,
                xBridgeUrl = bridges.baseUrl,
                xBridgeToken = bridges.token,
            )

            backendManager.start(
                bridgeConfig = config,
                listener = object : NativeHostListener {
                    override fun onNotification(channel: String, title: String, body: String, deepLink: String) {
                        NotificationChannels.postNotification(
                            context = this@EasyStockApplication,
                            kind = channel,
                            title = title,
                            body = body,
                            deepLink = deepLink,
                        )
                    }

                    override fun onLog(level: String, message: String) {
                        Log.d("EasyStockGo", "[$level] $message")
                    }
                },
            )
        }
    }

    private fun registerNetworkHandoverCallback() {
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        runCatching {
            cm.registerDefaultNetworkCallback(
                object : ConnectivityManager.NetworkCallback() {
                    override fun onAvailable(network: Network) {
                        backendManager.notifyNetworkChanged()
                    }
                },
            )
        }
    }

    override fun onTerminate() {
        bridgeServer.stop()
        super.onTerminate()
    }
}
