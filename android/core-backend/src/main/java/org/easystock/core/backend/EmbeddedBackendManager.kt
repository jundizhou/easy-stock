package org.easystock.core.backend

import android.content.Context
import android.util.Log
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.io.File
import java.lang.reflect.Proxy

/**
 * Manages the lifecycle of the in-process Go backend (`easystock.aar` generated
 * from `backend/mobile`) and seamlessly supports switching between local embedded
 * execution and a remote desktop companion instance.
 */
class EmbeddedBackendManager(
    private val context: Context,
    val preferences: SecurePreferences,
) {
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }
    private val _endpoint = MutableStateFlow<BackendEndpoint?>(null)
    val endpoint: StateFlow<BackendEndpoint?> = _endpoint.asStateFlow()

    private val _startupError = MutableStateFlow<String?>(null)
    val startupError: StateFlow<String?> = _startupError.asStateFlow()

    private val goMobileClass: Class<*>? by lazy {
        runCatching { Class.forName("org.easystock.mobile.Mobile") }
            .recoverCatching { Class.forName("mobile.Mobile") }
            .getOrNull()
    }

    private val goCallbackInterface: Class<*>? by lazy {
        runCatching { Class.forName("org.easystock.mobile.HostCallback") }
            .recoverCatching { Class.forName("mobile.HostCallback") }
            .getOrNull()
    }

    fun isEmbeddedLibraryBundled(): Boolean = goMobileClass != null

    suspend fun start(
        bridgeConfig: MobileStartConfig,
        listener: NativeHostListener,
    ): Result<BackendEndpoint> = withContext(Dispatchers.IO) {
        if (preferences.connectionMode == ConnectionMode.DESKTOP_COMPANION &&
            preferences.companionUrl.isNotBlank()
        ) {
            val remote = BackendEndpoint(
                backendUrl = preferences.companionUrl,
                token = preferences.companionToken,
                mode = ConnectionMode.DESKTOP_COMPANION,
                runtime = "companion",
            )
            _endpoint.value = remote
            _startupError.value = null
            return@withContext Result.success(remote)
        }

        val mobileCls = goMobileClass
        if (mobileCls == null) {
            val msg = "未检测到内嵌 Go 核心库 (easystock.aar)。请运行 scripts/build-android-backend.sh 构建，或在设置中切换到桌面伴侣模式。"
            _startupError.value = msg
            return@withContext Result.failure(IllegalStateException(msg))
        }

        runCatching {
            val configJson = json.encodeToString(bridgeConfig)
            val callbackIface = goCallbackInterface
            val callbackProxy = if (callbackIface != null) {
                Proxy.newProxyInstance(
                    callbackIface.classLoader,
                    arrayOf(callbackIface),
                ) { _, method, args ->
                    when (method.name) {
                        "onNotification" -> listener.onNotification(
                            channel = args?.getOrNull(0) as? String ?: "general",
                            title = args?.getOrNull(1) as? String ?: "easy-stock",
                            body = args?.getOrNull(2) as? String ?: "",
                            deepLink = args?.getOrNull(3) as? String ?: "easystock://cockpit",
                        )
                        "onLog" -> listener.onLog(
                            level = args?.getOrNull(0) as? String ?: "info",
                            message = args?.getOrNull(1) as? String ?: "",
                        )
                    }
                    null
                }
            } else {
                null
            }

            val startMethod = if (callbackIface != null) {
                mobileCls.getMethod("start", String::class.java, callbackIface)
            } else {
                mobileCls.getMethod("start", String::class.java, Any::class.java)
            }
            val rawResponse = startMethod.invoke(null, configJson, callbackProxy) as String
            val parsed = json.decodeFromString<MobileStartResponse>(rawResponse)
            require(parsed.ok && parsed.backendUrl.isNotBlank()) { "Go 内嵌引擎启动响应异常: $rawResponse" }

            val localEndpoint = BackendEndpoint(
                backendUrl = parsed.backendUrl,
                token = parsed.token,
                mode = ConnectionMode.LOCAL_EMBEDDED,
                runtime = parsed.runtime,
            )
            _endpoint.value = localEndpoint
            _startupError.value = null
            localEndpoint
        }.onFailure { err ->
            Log.e(TAG, "Failed to start embedded Go backend", err)
            _startupError.value = err.message ?: "启动本地后端失败"
        }
    }

    suspend fun switchToCompanion(url: String, token: String): BackendEndpoint {
        preferences.connectionMode = ConnectionMode.DESKTOP_COMPANION
        preferences.companionUrl = url
        preferences.companionToken = token
        val remote = BackendEndpoint(
            backendUrl = preferences.companionUrl,
            token = preferences.companionToken,
            mode = ConnectionMode.DESKTOP_COMPANION,
            runtime = "companion",
        )
        _endpoint.value = remote
        _startupError.value = null
        return remote
    }

    suspend fun setMonitorActive(enabled: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
        val mobileCls = goMobileClass ?: return@withContext Result.failure(IllegalStateException("Go 引擎未加载"))
        runCatching {
            mobileCls.getMethod("setMonitorActive", Boolean::class.javaPrimitiveType).invoke(null, enabled)
            Unit
        }
    }

    suspend fun runScheduledJob(jobName: String): Result<String> = withContext(Dispatchers.IO) {
        val mobileCls = goMobileClass ?: return@withContext Result.failure(IllegalStateException("Go 引擎未加载"))
        runCatching {
            mobileCls.getMethod("runScheduledJob", String::class.java).invoke(null, jobName) as String
        }
    }

    fun notifyNetworkChanged() {
        runCatching {
            goMobileClass?.getMethod("notifyNetworkChanged")?.invoke(null)
        }
    }

    fun healthSnapshot(): MobileHealthSnapshot {
        val raw = runCatching {
            goMobileClass?.getMethod("health")?.invoke(null) as? String
        }.getOrNull() ?: return MobileHealthSnapshot(running = false)
        return runCatching { json.decodeFromString<MobileHealthSnapshot>(raw) }
            .getOrDefault(MobileHealthSnapshot(running = false))
    }

    suspend fun exportBackupArchive(): Result<File> = withContext(Dispatchers.IO) {
        val mobileCls = goMobileClass ?: return@withContext Result.failure(IllegalStateException("Go 引擎未加载"))
        runCatching {
            val outDir = File(context.cacheDir, "backups").apply { mkdirs() }
            val dest = File(outDir, "easy-stock-backup-${System.currentTimeMillis()}.zip")
            mobileCls.getMethod("exportBackupZip", String::class.java).invoke(null, dest.absolutePath)
            dest
        }
    }

    suspend fun stop() = withContext(Dispatchers.IO) {
        runCatching {
            goMobileClass?.getMethod("stop")?.invoke(null)
        }
        _endpoint.value = null
    }

    private companion object {
        const val TAG = "EmbeddedBackend"
    }
}
