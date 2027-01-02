package org.easystock.core.bridges

import android.content.Context
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.withTimeout
import org.chromium.net.CronetEngine
import org.chromium.net.CronetException
import org.chromium.net.UrlRequest
import org.chromium.net.UrlResponseInfo
import java.io.ByteArrayOutputStream
import java.net.URI
import java.nio.ByteBuffer
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors

data class Push2ForwardResult(
    val status: Int,
    val contentType: String,
    val body: ByteArray,
)

/**
 * Android counterpart of `desktop/eastmoney-push2-bridge.cjs`.
 * Uses Chromium's native Cronet stack (BoringSSL + HTTP/2 browser fingerprint)
 * to forward allowlisted `push2*.eastmoney.com/api/` quote & intraday fund-flow
 * requests that reject non-browser Go/curl TLS clients.
 */
class EastmoneyCronetBridge(
    context: Context,
    private val sessionBridge: EastmoneySessionBridge,
) {
    private val executor = Executors.newFixedThreadPool(4)
    private val cronetEngine: CronetEngine = CronetEngine.Builder(context.applicationContext)
        .enableHttp2(true)
        .enableQuic(false)
        .setUserAgent(EastmoneySessionBridge.DESKTOP_CHROME_UA)
        .build()

    private data class FailureState(val count: Int, val retryAtMs: Long)
    private val cooldowns = ConcurrentHashMap<String, FailureState>()

    fun parseAllowlistedTarget(rawUrl: String?): URI? {
        if (rawUrl.isNullOrBlank()) return null
        val uri = runCatching { URI(rawUrl.trim()) }.getOrNull() ?: return null
        if (uri.scheme != "https" && uri.scheme != "http") return null
        val host = uri.host?.lowercase() ?: return null
        if (!PUSH2_HOST_REGEX.matches(host)) return null
        val path = uri.path ?: return null
        if (!path.startsWith("/api/")) return null
        return uri
    }

    suspend fun forward(targetUri: URI): Push2ForwardResult {
        val key = "${targetUri.host}:${targetUri.path}"
        val now = System.currentTimeMillis()
        cooldowns[key]?.let { prev ->
            if (prev.retryAtMs > now) {
                throw Push2CooldownException("push2_cooldown")
            }
        }

        return try {
            val result = executeCronetGet(targetUri.toString())
            cooldowns.remove(key)
            result
        } catch (err: Throwable) {
            val prevCount = cooldowns[key]?.count ?: 0
            val nextCount = (prevCount + 1).coerceAtMost(5)
            val backoffMs = (2_000L shl (nextCount - 1)).coerceAtMost(30_000L)
            cooldowns[key] = FailureState(nextCount, System.currentTimeMillis() + backoffMs)
            throw err
        }
    }

    private suspend fun executeCronetGet(url: String): Push2ForwardResult = withTimeout(REQUEST_TIMEOUT_MS) {
        val deferred = CompletableDeferred<Push2ForwardResult>()
        val out = ByteArrayOutputStream()

        val callback = object : UrlRequest.Callback() {
            override fun onRedirectReceived(request: UrlRequest, info: UrlResponseInfo, newLocationUrl: String) {
                request.followRedirect()
            }

            override fun onResponseStarted(request: UrlRequest, info: UrlResponseInfo) {
                request.read(ByteBuffer.allocateDirect(32 * 1024))
            }

            override fun onReadCompleted(request: UrlRequest, info: UrlResponseInfo, byteBuffer: ByteBuffer) {
                byteBuffer.flip()
                val remaining = byteBuffer.remaining()
                if (out.size() + remaining > MAX_BODY_BYTES) {
                    request.cancel()
                    deferred.completeExceptionally(IllegalStateException("东方财富 push2 响应过大"))
                    return
                }
                val chunk = ByteArray(remaining)
                byteBuffer.get(chunk)
                out.write(chunk)
                byteBuffer.clear()
                request.read(byteBuffer)
            }

            override fun onSucceeded(request: UrlRequest, info: UrlResponseInfo) {
                val contentType = info.allHeaders["content-type"]?.firstOrNull()
                    ?: info.allHeaders["Content-Type"]?.firstOrNull()
                    ?: "application/json; charset=utf-8"
                deferred.complete(
                    Push2ForwardResult(
                        status = info.httpStatusCode,
                        contentType = contentType,
                        body = out.toByteArray(),
                    ),
                )
            }

            override fun onFailed(request: UrlRequest, info: UrlResponseInfo?, error: CronetException) {
                deferred.completeExceptionally(error)
            }

            override fun onCanceled(request: UrlRequest, info: UrlResponseInfo?) {
                if (!deferred.isCompleted) {
                    deferred.completeExceptionally(IllegalStateException("东方财富 push2 请求已取消"))
                }
            }
        }

        val builder = cronetEngine.newUrlRequestBuilder(url, callback, executor)
            .setHttpMethod("GET")
            .addHeader("Accept", "application/json, text/plain, */*")
            .addHeader("Accept-Language", "zh-CN,zh;q=0.9")
            .addHeader("Referer", "https://quote.eastmoney.com/")

        sessionBridge.currentCookieHeader()?.let { cookie ->
            builder.addHeader("Cookie", cookie)
        }

        val req = builder.build()
        req.start()
        try {
            deferred.await()
        } catch (err: Throwable) {
            req.cancel()
            throw err
        }
    }

    fun shutdown() {
        runCatching { cronetEngine.shutdown() }
        executor.shutdownNow()
    }

    class Push2CooldownException(message: String) : RuntimeException(message)

    companion object {
        private val PUSH2_HOST_REGEX = Regex("""^(?:\d{1,3}\.)?push2(?:delay|his)?\.eastmoney\.com$""")
        private const val REQUEST_TIMEOUT_MS = 15_000L
        private const val MAX_BODY_BYTES = 2 * 1024 * 1024
    }
}
