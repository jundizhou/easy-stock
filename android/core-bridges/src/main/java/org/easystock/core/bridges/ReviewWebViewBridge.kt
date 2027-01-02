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
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable
data class CollectedArticle(
    val title: String = "",
    val original_url: String = "",
    val content_text: String = "",
    val published_at: String = "",
)

@Serializable
data class ReviewCollectionPayload(
    val author_name: String = "",
    val external_id: String = "",
    val articles: List<CollectedArticle> = emptyList(),
    val error: String = "",
)

/**
 * Android counterpart of `desktop/xueqiu-browser-bridge.cjs`,
 * `desktop/taoguba-browser-bridge.cjs`, and `desktop/x-browser-bridge.cjs`.
 * Uses an offscreen WebView forced to a desktop Chrome User-Agent so the same
 * desktop DOM selectors work reliably using cookies persisted by ReviewLoginActivity.
 */
class ReviewWebViewBridge(
    private val context: Context,
) {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val json = Json { ignoreUnknownKeys = true }

    fun hasLoginCookies(source: String): Boolean {
        val url = when (source.lowercase()) {
            "xueqiu" -> "https://xueqiu.com/"
            "taoguba" -> "https://www.tgb.cn/"
            "x" -> "https://x.com/"
            else -> return false
        }
        val cookie = runCatching { CookieManager.getInstance().getCookie(url) }.getOrNull().orEmpty()
        return when (source.lowercase()) {
            "xueqiu" -> cookie.contains("xq_a_token=") || cookie.contains("u=")
            "taoguba" -> cookie.contains("tgbuser=") || cookie.contains("JSESSIONID=")
            "x" -> cookie.contains("auth_token=") || cookie.contains("ct0=")
            else -> false
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    suspend fun collect(
        source: String,
        homepageUrl: String,
        limit: Int = 5,
    ): ReviewCollectionPayload = withTimeout(45_000L) {
        val safeLimit = limit.coerceIn(1, 5)
        var webView: WebView? = null
        val loaded = CompletableDeferred<Unit>()

        mainHandler.post {
            val wv = WebView(context.applicationContext)
            webView = wv
            CookieManager.getInstance().setAcceptCookie(true)
            CookieManager.getInstance().setAcceptThirdPartyCookies(wv, true)
            wv.settings.apply {
                javaScriptEnabled = true
                domStorageEnabled = true
                cacheMode = WebSettings.LOAD_DEFAULT
                userAgentString = EastmoneySessionBridge.DESKTOP_CHROME_UA
            }
            wv.webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, url: String?) {
                    loaded.complete(Unit)
                }
            }
            wv.loadUrl(homepageUrl)
        }

        try {
            loaded.await()
            delay(2_200L)
            val script = extractionScriptFor(source.lowercase(), safeLimit)
            val rawResult = evaluateJs(webView!!, script)
            val unquoted = unquoteJsJson(rawResult)
            val parsed = json.decodeFromString<ReviewCollectionPayload>(unquoted)
            if (parsed.error.isNotBlank()) {
                error(parsed.error)
            }
            parsed
        } finally {
            mainHandler.post {
                webView?.stopLoading()
                webView?.destroy()
            }
        }
    }

    private suspend fun evaluateJs(webView: WebView, script: String): String {
        val result = CompletableDeferred<String>()
        mainHandler.post {
            webView.evaluateJavascript(script) { value ->
                result.complete(value ?: "{}")
            }
        }
        return result.await()
    }

    private fun unquoteJsJson(raw: String): String {
        val trimmed = raw.trim()
        if (trimmed.startsWith("\"") && trimmed.endsWith("\"")) {
            return runCatching { json.decodeFromString<String>(trimmed) }.getOrDefault(trimmed)
        }
        return trimmed
    }

    private fun extractionScriptFor(source: String, limit: Int): String = when (source) {
        "xueqiu" -> """
            (function() {
              const clean = (s, n) => String(s || '').replace(/\u00a0/g, ' ').replace(/\n{3,}/g, '\n\n').trim().slice(0, n || 50000);
              const body = clean(document.body?.innerText || '', 80000);
              if (/滑动验证|安全验证|验证码/.test(document.title + '\n' + body)) {
                return JSON.stringify({ error: '雪球要求安全验证，请在设置中打开雪球登录窗口完成验证' });
              }
              const author = clean(document.querySelector('.profiles__hd__name, .user-name, h1')?.textContent || document.title, 120);
              const articles = [];
              const seen = new Set();
              for (const item of document.querySelectorAll('article, .timeline__item')) {
                if (articles.length >= $limit) break;
                const a = item.querySelector('a[href*="/"]');
                const href = a ? new URL(a.getAttribute('href'), location.href).toString() : location.href;
                if (seen.has(href)) continue;
                seen.add(href);
                const text = clean(item.innerText || '', 30000);
                if (text.length < 20) continue;
                const title = clean(text.split('\n')[0] || author, 200);
                articles.push({ title, original_url: href, content_text: text, published_at: '' });
              }
              return JSON.stringify({ author_name: author, external_id: location.pathname.replace(/\W+/g, ''), articles, error: '' });
            })();
        """.trimIndent()

        "taoguba" -> """
            (function() {
              const clean = (s, n) => String(s || '').replace(/\u00a0/g, ' ').replace(/\n{3,}/g, '\n\n').trim().slice(0, n || 50000);
              const body = clean(document.body?.innerText || '', 80000);
              if (/滑动验证|访问验证|安全验证/.test(document.title + '\n' + body)) {
                return JSON.stringify({ error: '淘股吧要求安全验证，请在设置中重新登录淘股吧' });
              }
              const author = clean(document.querySelector('.blog-name, .blog_user_name, h1')?.textContent || document.title, 120);
              const articles = [];
              const seen = new Set();
              for (const a of document.querySelectorAll('a[href*="/a/"]')) {
                if (articles.length >= $limit) break;
                const href = new URL(a.getAttribute('href'), location.href).toString();
                if (seen.has(href)) continue;
                seen.add(href);
                const card = a.closest('li, tr, article, div') || a.parentElement;
                const text = clean(card?.innerText || a.textContent || '', 30000);
                const title = clean(a.getAttribute('title') || a.textContent || text.split('\n')[0], 200);
                if (!title || text.length < 15) continue;
                articles.push({ title, original_url: href, content_text: text, published_at: '' });
              }
              return JSON.stringify({ author_name: author, external_id: location.pathname.replace(/\W+/g, ''), articles, error: '' });
            })();
        """.trimIndent()

        else -> """
            (function() {
              const clean = (s, n) => String(s || '').replace(/\n{3,}/g, '\n\n').trim().slice(0, n || 30000);
              if (/\/login|\/i\/flow\/login/.test(location.pathname)) {
                return JSON.stringify({ error: 'X 会话已过期，请在设置中重新登录 X' });
              }
              const articles = [];
              for (const card of document.querySelectorAll('article[data-testid="tweet"]')) {
                if (articles.length >= $limit) break;
                const text = clean(card.querySelector('[data-testid="tweetText"]')?.innerText || '', 20000);
                const timeEl = card.querySelector('time[datetime]');
                const link = timeEl?.closest('a[href]');
                if (!text || !link) continue;
                articles.push({
                  title: text.slice(0, 100),
                  original_url: new URL(link.getAttribute('href'), 'https://x.com').toString(),
                  content_text: text,
                  published_at: timeEl.getAttribute('datetime') || '',
                });
              }
              return JSON.stringify({ author_name: document.title, external_id: location.pathname.replace(/\W+/g, ''), articles, error: '' });
            })();
        """.trimIndent()
    }
}
