package org.easystock.core.bridges

import android.annotation.SuppressLint
import android.content.Context
import android.os.Handler
import android.os.Looper
import android.webkit.CookieManager
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeout
import java.time.Instant

data class EastmoneySession(
    val cookie: String,
    val expiresAtIso: String,
    val expiresAtMs: Long,
)

/**
 * Android counterpart of `desktop/eastmoney-session-bridge.cjs`.
 * Loads Eastmoney's public board fund-flow page inside an offscreen Chromium
 * WebView so `ewtsdk` mints a genuine `nid18` session cookie, then hands that
 * cookie to the embedded Go backend for `fflow/kline` intraday requests.
 */
class EastmoneySessionBridge(
    private val context: Context,
) {
    private val mutex = Mutex()
    private val mainHandler = Handler(Looper.getMainLooper())
    @Volatile
    private var cached: EastmoneySession? = null

    suspend fun getSession(refresh: Boolean = false): EastmoneySession {
        val current = cached
        if (!refresh && current != null && current.expiresAtMs - EXPIRY_GUARD_MS > System.currentTimeMillis()) {
            return current
        }
        return mutex.withLock {
            val again = cached
            if (!refresh && again != null && again.expiresAtMs - EXPIRY_GUARD_MS > System.currentTimeMillis()) {
                return@withLock again
            }
            val acquired = runCatching { acquireViaOffscreenWebView() }.getOrElse { err ->
                cached?.let { return@withLock it }
                throw err
            }
            cached = acquired
            acquired
        }
    }

    fun currentCookieHeader(): String? {
        val direct = cached?.cookie
        if (!direct.isNullOrBlank()) return direct
        return runCatching {
            CookieManager.getInstance().getCookie(SESSION_PAGE_URL)
        }.getOrNull()?.takeIf { it.contains("nid18=") }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private suspend fun acquireViaOffscreenWebView(): EastmoneySession = withTimeout(WARM_TIMEOUT_MS) {
        val existing = extractNid18(CookieManager.getInstance().getCookie(SESSION_PAGE_URL))
        val pageLoaded = CompletableDeferred<Unit>()
        var webView: WebView? = null

        mainHandler.post {
            val wv = WebView(context.applicationContext)
            webView = wv
            CookieManager.getInstance().setAcceptCookie(true)
            CookieManager.getInstance().setAcceptThirdPartyCookies(wv, true)
            wv.settings.apply {
                javaScriptEnabled = true
                domStorageEnabled = true
                cacheMode = WebSettings.LOAD_DEFAULT
                userAgentString = DESKTOP_CHROME_UA
            }
            wv.webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, url: String?) {
                    pageLoaded.complete(Unit)
                }
            }
            wv.loadUrl(SESSION_PAGE_URL)
        }

        try {
            val deadline = System.currentTimeMillis() + WARM_TIMEOUT_MS - 1_000
            while (System.currentTimeMillis() < deadline) {
                val rawCookie = CookieManager.getInstance().getCookie(SESSION_PAGE_URL)
                val nid18 = extractNid18(rawCookie)
                if (!nid18.isNullOrBlank() && (nid18 != existing || pageLoaded.isCompleted)) {
                    CookieManager.getInstance().flush()
                    val expiresMs = System.currentTimeMillis() + FALLBACK_TTL_MS
                    return@withTimeout EastmoneySession(
                        cookie = "nid18=$nid18",
                        expiresAtIso = Instant.ofEpochMilli(expiresMs).toString(),
                        expiresAtMs = expiresMs,
                    )
                }
                delay(POLL_INTERVAL_MS)
            }
            error("东方财富会话未在超时内下发有效的 nid18")
        } finally {
            mainHandler.post {
                webView?.stopLoading()
                webView?.destroy()
            }
        }
    }

    private fun extractNid18(raw: String?): String? {
        if (raw.isNullOrBlank()) return null
        return raw.split(';')
            .map { it.trim() }
            .firstOrNull { it.startsWith("nid18=") }
            ?.substringAfter("nid18=")
            ?.trim()
            ?.takeIf { it.isNotEmpty() }
    }

    companion object {
        private const val SESSION_PAGE_URL = "https://data.eastmoney.com/bkzj/gn.html"
        private const val WARM_TIMEOUT_MS = 20_000L
        private const val POLL_INTERVAL_MS = 300L
        private const val FALLBACK_TTL_MS = 10 * 60 * 1_000L
        private const val EXPIRY_GUARD_MS = 30 * 1_000L
        const val DESKTOP_CHROME_UA =
            "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
    }
}
