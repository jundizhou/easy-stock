package org.easystock.core.scheduler

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import java.util.concurrent.atomic.AtomicInteger

object NotificationChannels {
    const val CHANNEL_MONITOR_ALERTS = "monitor_alerts"
    const val CHANNEL_RESEARCH_DONE = "research_done"
    const val CHANNEL_DAILY_REVIEW = "daily_review"
    const val CHANNEL_FOREGROUND_SERVICE = "foreground_service"

    private val nextId = AtomicInteger(1000)

    fun ensureCreated(context: Context) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val mgr = context.getSystemService(NotificationManager::class.java) ?: return
        mgr.createNotificationChannels(
            listOf(
                NotificationChannel(
                    CHANNEL_MONITOR_ALERTS,
                    "盘中盯盘预警",
                    NotificationManager.IMPORTANCE_HIGH,
                ).apply { description = "自选股止盈止损、交易所异动与智能雷达预警" },
                NotificationChannel(
                    CHANNEL_RESEARCH_DONE,
                    "AI 投研报告完成",
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply { description = "个股深度研究与持仓体检报告生成完成提醒" },
                NotificationChannel(
                    CHANNEL_DAILY_REVIEW,
                    "大V复盘与每日共识",
                    NotificationManager.IMPORTANCE_DEFAULT,
                ).apply { description = "晚间大V自动复盘与次日剧本推送" },
                NotificationChannel(
                    CHANNEL_FOREGROUND_SERVICE,
                    "盘中监控与后台研究保活",
                    NotificationManager.IMPORTANCE_LOW,
                ).apply { description = "保持交易时段盯盘与长耗时研究任务不被系统中断" },
            ),
        )
    }

    fun postNotification(
        context: Context,
        kind: String,
        title: String,
        body: String,
        deepLink: String,
    ) {
        ensureCreated(context)
        val channelId = when (kind) {
            "monitor_alert" -> CHANNEL_MONITOR_ALERTS
            "daily_review" -> CHANNEL_DAILY_REVIEW
            else -> CHANNEL_RESEARCH_DONE
        }
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(deepLink)).apply {
            `package` = context.packageName
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val pending = PendingIntent.getActivity(
            context,
            nextId.incrementAndGet(),
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        val notification = NotificationCompat.Builder(context, channelId)
            .setSmallIcon(android.R.drawable.ic_dialog_info)
            .setContentTitle(title.ifBlank { "easy-stock 提醒" })
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setContentIntent(pending)
            .setAutoCancel(true)
            .setPriority(
                if (channelId == CHANNEL_MONITOR_ALERTS) NotificationCompat.PRIORITY_HIGH
                else NotificationCompat.PRIORITY_DEFAULT,
            )
            .build()

        runCatching {
            NotificationManagerCompat.from(context).notify(nextId.incrementAndGet(), notification)
        }
    }
}
