package org.easystock.core.bridges

import android.content.Context
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.cio.CIO
import io.ktor.server.engine.EmbeddedServer
import io.ktor.server.engine.embeddedServer
import io.ktor.server.request.receiveText
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.post
import io.ktor.server.routing.routing
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import java.net.ServerSocket
import java.security.SecureRandom

data class LocalBridgeEndpoints(
    val baseUrl: String,
    val token: String,
)

/**
 * Hosts a single loopback Ktor CIO HTTP server on `127.0.0.1:<random-port>`
 * implementing the exact same local bridge protocols as Electron:
 *   - GET  /health
 *   - GET  /v1/eastmoney/session
 *   - GET  /v1/eastmoney/push2?url=...
 *   - POST /v1/xueqiu/collect
 *   - POST /v1/taoguba/collect
 *   - POST /v1/x/collect
 */
class LocalBridgeServer(
    context: Context,
) {
    val sessionBridge = EastmoneySessionBridge(context)
    val cronetBridge = EastmoneyCronetBridge(context, sessionBridge)
    val reviewBridge = ReviewWebViewBridge(context)

    private val json = Json { ignoreUnknownKeys = true }
    private val token: String = ByteArray(24).also { SecureRandom().nextBytes(it) }
        .joinToString("") { "%02x".format(it) }

    private var server: EmbeddedServer<*, *>? = null
    private var boundEndpoints: LocalBridgeEndpoints? = null

    fun start(): LocalBridgeEndpoints {
        boundEndpoints?.let { return it }
        val freePort = ServerSocket(0).use { it.localPort }
        val engine = embeddedServer(CIO, host = "127.0.0.1", port = freePort) {
            routing {
                get("/health") {
                    if (!verifyAuth(call)) return@get
                    call.respondText("""{"ok":true}""", ContentType.Application.Json)
                }

                get("/v1/eastmoney/session") {
                    if (!verifyAuth(call)) return@get
                    val refresh = call.request.queryParameters["refresh"]?.lowercase() in setOf("1", "true")
                    runCatching { sessionBridge.getSession(refresh) }
                        .onSuccess { sess ->
                            val payload = buildJsonObject {
                                put("ok", true)
                                put("data", buildJsonObject {
                                    put("cookie", sess.cookie)
                                    put("expires_at", sess.expiresAtIso)
                                })
                            }
                            call.respondText(payload.toString(), ContentType.Application.Json)
                        }
                        .onFailure { err ->
                            call.respondText(
                                buildJsonObject {
                                    put("ok", false)
                                    put("error", err.message ?: "东方财富会话获取失败")
                                }.toString(),
                                ContentType.Application.Json,
                                HttpStatusCode.BadGateway,
                            )
                        }
                }

                get("/v1/eastmoney/push2") {
                    if (!verifyAuth(call)) return@get
                    val rawTarget = call.request.queryParameters["url"]
                    val target = cronetBridge.parseAllowlistedTarget(rawTarget)
                    if (target == null) {
                        call.respondText(
                            """{"ok":false,"error":"unsupported push2 url"}""",
                            ContentType.Application.Json,
                            HttpStatusCode.BadRequest,
                        )
                        return@get
                    }
                    runCatching { cronetBridge.forward(target) }
                        .onSuccess { res ->
                            val payload = buildJsonObject {
                                put("ok", true)
                                put("data", buildJsonObject {
                                    put("status", res.status)
                                    put("content_type", res.contentType)
                                    put("body", res.body.toString(Charsets.UTF_8))
                                })
                            }
                            call.respondText(payload.toString(), ContentType.Application.Json)
                        }
                        .onFailure { err ->
                            val status = if (err is EastmoneyCronetBridge.Push2CooldownException) {
                                HttpStatusCode.ServiceUnavailable
                            } else {
                                HttpStatusCode.BadGateway
                            }
                            call.respondText(
                                buildJsonObject {
                                    put("ok", false)
                                    put("error", err.message ?: "push2 转发失败")
                                }.toString(),
                                ContentType.Application.Json,
                                status,
                            )
                        }
                }

                for (source in listOf("xueqiu", "taoguba", "x")) {
                    post("/v1/$source/collect") {
                        if (!verifyAuth(call)) return@post
                        runCatching {
                            val body = json.parseToJsonElement(call.receiveText()).jsonObject
                            val homepageUrl = body["homepage_url"]?.jsonPrimitive?.content.orEmpty()
                            val limit = body["limit"]?.jsonPrimitive?.intOrNull ?: 5
                            require(homepageUrl.startsWith("https://")) { "仅允许访问 HTTPS 页面" }
                            reviewBridge.collect(source, homepageUrl, limit)
                        }.onSuccess { data ->
                            val payload = buildJsonObject {
                                put("ok", true)
                                put("data", json.parseToJsonElement(json.encodeToString(data)))
                            }
                            call.respondText(payload.toString(), ContentType.Application.Json)
                        }.onFailure { err ->
                            call.respondText(
                                buildJsonObject {
                                    put("ok", false)
                                    put("error", err.message ?: "${source} 采集失败")
                                }.toString(),
                                ContentType.Application.Json,
                                HttpStatusCode.BadGateway,
                            )
                        }
                    }
                }
            }
        }
        engine.start(wait = false)
        server = engine
        val endpoints = LocalBridgeEndpoints(baseUrl = "http://127.0.0.1:$freePort", token = token)
        boundEndpoints = endpoints
        return endpoints
    }

    private suspend fun verifyAuth(call: ApplicationCall): Boolean {
        val browserToken = call.request.headers["X-A-Stock-Browser-Token"]?.trim()
        val bearer = call.request.headers["Authorization"]?.removePrefix("Bearer ")?.trim()
        if (browserToken == token || bearer == token) return true
        call.respondText("""{"ok":false,"error":"unauthorized"}""", ContentType.Application.Json, HttpStatusCode.Unauthorized)
        return false
    }

    fun stop() {
        runCatching { server?.stop(500, 1_500) }
        server = null
        boundEndpoints = null
        cronetBridge.shutdown()
    }
}
