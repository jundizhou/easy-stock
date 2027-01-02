package org.easystock.core.bridges

import android.util.Log
import android.webkit.JavascriptInterface
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.easystock.core.backend.BackendEndpoint

/**
 * Native bridge injected into hybrid WebViews to expose the exact `window.aStock`
 * surface expected by `frontend/src/lib/backend.ts` (matching `desktop/preload.cjs`).
 */
class AStockJsBridge(
    private val endpointProvider: () -> BackendEndpoint?,
    private val reviewBridge: ReviewWebViewBridge,
    private val onOpenReviewLogin: (source: String, homepageUrl: String) -> Unit,
    private val onOpenExternalUrl: (url: String) -> Unit,
    private val onThemeChanged: (dark: Boolean) -> Unit,
) {
    @JavascriptInterface
    fun getBackendConfigJson(): String {
        val ep = endpointProvider() ?: return """{"backendUrl":"","token":""}"""
        return buildJsonObject {
            put("backendUrl", ep.backendUrl)
            put("token", ep.token)
        }.toString()
    }

    @JavascriptInterface
    fun setTitleBarTheme(dark: Boolean): Boolean {
        onThemeChanged(dark)
        return true
    }

    @JavascriptInterface
    fun getBrowserAuthStatusJson(source: String): String {
        val configured = reviewBridge.hasLoginCookies(source)
        return buildJsonObject {
            put("configured", configured)
            put("message", if (configured) "已检测到本地登录会话" else "尚未登录")
        }.toString()
    }

    @JavascriptInterface
    fun openReviewSourceLogin(source: String, homepageUrl: String) {
        onOpenReviewLogin(source, homepageUrl)
    }

    @JavascriptInterface
    fun logRuntimeEvent(level: String, feature: String, message: String) {
        Log.d("EasyStockWeb", "[$level][$feature] $message")
    }

    @JavascriptInterface
    fun openOfficialWebsite() {
        onOpenExternalUrl("https://easy-stock.org")
    }

    companion object {
        const val JS_OBJECT_NAME = "__aStockAndroid"

        /**
         * Injected before React mounts so `resolveBackendConfig()` and `SettingsDrawer`
         * transparently use Android native capabilities without desktop Electron IPC.
         */
        fun bootstrapScript(): String = """
            (function() {
              if (window.aStock) return;
              const nativeBridge = window.$JS_OBJECT_NAME;
              if (!nativeBridge) return;
              window.aStock = {
                getBackendConfig: async () => JSON.parse(nativeBridge.getBackendConfigJson()),
                setTitleBarTheme: async (dark) => nativeBridge.setTitleBarTheme(Boolean(dark)),
                getBrowserAuthStatus: async (_profileId, source = 'xueqiu') =>
                  JSON.parse(nativeBridge.getBrowserAuthStatusJson(String(source || 'xueqiu'))),
                openReviewSourceLogin: async (source, _profileId, homepageURL) => {
                  nativeBridge.openReviewSourceLogin(String(source || 'xueqiu'), String(homepageURL || ''));
                  return JSON.parse(nativeBridge.getBrowserAuthStatusJson(String(source || 'xueqiu')));
                },
                openXueqiuLogin: async (_profileId, homepageURL) => {
                  nativeBridge.openReviewSourceLogin('xueqiu', String(homepageURL || 'https://xueqiu.com/'));
                  return JSON.parse(nativeBridge.getBrowserAuthStatusJson('xueqiu'));
                },
                logRuntimeEvent: async (entry) => {
                  nativeBridge.logRuntimeEvent(String(entry?.level || 'info'), String(entry?.feature || 'web'), String(entry?.message || ''));
                  return true;
                },
                openOfficialWebsite: async () => { nativeBridge.openOfficialWebsite(); },
              };
            })();
        """.trimIndent()
    }
}
