package org.easystock.core.backend

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

enum class ConnectionMode {
    LOCAL_EMBEDDED,
    DESKTOP_COMPANION,
}

@Serializable
data class BackendEndpoint(
    val backendUrl: String,
    val token: String,
    val mode: ConnectionMode = ConnectionMode.LOCAL_EMBEDDED,
    val runtime: String = "eino",
)

@Serializable
data class MobileStartConfig(
    @SerialName("data_dir") val dataDir: String,
    @SerialName("addr") val addr: String = "127.0.0.1:0",
    @SerialName("token") val token: String = "",
    @SerialName("app_version") val appVersion: String = "2.0.3-android",
    @SerialName("default_runtime") val defaultRuntime: String = "eino",
    @SerialName("enable_continuous_schedulers") val enableContinuousSchedulers: Boolean = false,
    @SerialName("eastmoney_push2_bridge_url") val eastmoneyPush2BridgeUrl: String = "",
    @SerialName("eastmoney_push2_bridge_token") val eastmoneyPush2BridgeToken: String = "",
    @SerialName("eastmoney_session_bridge_url") val eastmoneySessionBridgeUrl: String = "",
    @SerialName("eastmoney_session_bridge_token") val eastmoneySessionBridgeToken: String = "",
    @SerialName("xueqiu_bridge_url") val xueqiuBridgeUrl: String = "",
    @SerialName("xueqiu_bridge_token") val xueqiuBridgeToken: String = "",
    @SerialName("taoguba_bridge_url") val taogubaBridgeUrl: String = "",
    @SerialName("taoguba_bridge_token") val taogubaBridgeToken: String = "",
    @SerialName("x_bridge_url") val xBridgeUrl: String = "",
    @SerialName("x_bridge_token") val xBridgeToken: String = "",
)

@Serializable
data class MobileStartResponse(
    val ok: Boolean = false,
    @SerialName("backend_url") val backendUrl: String = "",
    val port: Int = 0,
    val token: String = "",
    val runtime: String = "eino",
)

@Serializable
data class MobileHealthSnapshot(
    val running: Boolean = false,
    @SerialName("backend_url") val backendUrl: String = "",
    val port: Int = 0,
    @SerialName("monitor_active") val monitorActive: Boolean = false,
    @SerialName("active_runtime") val activeRuntime: String = "eino",
)

interface NativeHostListener {
    fun onNotification(channel: String, title: String, body: String, deepLink: String)
    fun onLog(level: String, message: String)
}
