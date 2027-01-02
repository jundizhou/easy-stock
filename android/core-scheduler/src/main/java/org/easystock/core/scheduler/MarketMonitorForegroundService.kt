package org.easystock.core.scheduler

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import org.easystock.core.backend.EmbeddedBackendManager

/**
 * Keeps real-time watchlist monitoring (09:15-15:05) or long-running AI research
 * alive while the user switches apps, preventing Android Doze from killing
 * in-flight requests.
 */
class MarketMonitorForegroundService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            scope.launch {
                backendProvider?.invoke()?.setMonitorActive(false)
                stopSelf()
            }
            return START_NOT_STICKY
        }

        val label = intent?.getStringExtra(EXTRA_STATUS_TEXT) ?: "盘中盯盘监控运行中 · 实时跟踪自选异动"
        NotificationChannels.ensureCreated(this)
        val notification = NotificationCompat.Builder(this, NotificationChannels.CHANNEL_FOREGROUND_SERVICE)
            .setSmallIcon(android.R.drawable.ic_menu_compass)
            .setContentTitle("easy-stock 投研引擎")
            .setContentText(label)
            .setOngoing(true)
            .build()

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }

        if (intent?.getBooleanExtra(EXTRA_ENABLE_MONITOR, true) == true) {
            scope.launch {
                backendProvider?.invoke()?.setMonitorActive(true)
            }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        scope.launch {
            backendProvider?.invoke()?.setMonitorActive(false)
        }
        scope.cancel()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    companion object {
        private const val NOTIFICATION_ID = 2001
        const val ACTION_START = "org.easystock.action.START_MONITOR"
        const val ACTION_STOP = "org.easystock.action.STOP_MONITOR"
        const val EXTRA_STATUS_TEXT = "status_text"
        const val EXTRA_ENABLE_MONITOR = "enable_monitor"

        @Volatile
        var backendProvider: (() -> EmbeddedBackendManager?)? = null

        fun startMonitoring(context: Context, statusText: String = "盘中盯盘监控运行中 · 实时跟踪自选异动") {
            val intent = Intent(context, MarketMonitorForegroundService::class.java).apply {
                action = ACTION_START
                putExtra(EXTRA_STATUS_TEXT, statusText)
                putExtra(EXTRA_ENABLE_MONITOR, true)
            }
            ContextCompat.startForegroundService(context, intent)
        }

        fun stopMonitoring(context: Context) {
            val intent = Intent(context, MarketMonitorForegroundService::class.java).apply {
                action = ACTION_STOP
            }
            context.startService(intent)
        }
    }
}
