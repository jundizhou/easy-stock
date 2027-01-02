package org.easystock.core.scheduler

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import androidx.work.workDataOf
import java.util.concurrent.TimeUnit

/**
 * Battery-friendly WorkManager worker that wakes up to run a single bounded Go
 * maintenance job (`review-sync`, `market-emotion`, `theme-library`, `mastery-refresh`)
 * and immediately returns to sleep.
 */
class ScheduledResearchWorker(
    appContext: Context,
    params: WorkerParameters,
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val jobName = inputData.getString(KEY_JOB_NAME) ?: return Result.failure()
        val backend = MarketMonitorForegroundService.backendProvider?.invoke()
            ?: return Result.retry()

        return backend.runScheduledJob(jobName).fold(
            onSuccess = { Result.success() },
            onFailure = { if (runAttemptCount < 2) Result.retry() else Result.failure() },
        )
    }

    companion object {
        const val KEY_JOB_NAME = "job_name"

        fun scheduleDefaultPeriodicJobs(context: Context) {
            val workManager = WorkManager.getInstance(context)
            val networkRequired = Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build()

            val jobs = listOf(
                "review-sync" to 6L,
                "market-emotion" to 12L,
                "theme-library" to 24L,
                "mastery-refresh" to 24L,
            )
            for ((jobName, hours) in jobs) {
                val request = PeriodicWorkRequestBuilder<ScheduledResearchWorker>(hours, TimeUnit.HOURS)
                    .setConstraints(networkRequired)
                    .setInputData(workDataOf(KEY_JOB_NAME to jobName))
                    .build()
                workManager.enqueueUniquePeriodicWork(
                    "easy_stock_$jobName",
                    ExistingPeriodicWorkPolicy.KEEP,
                    request,
                )
            }
        }
    }
}
