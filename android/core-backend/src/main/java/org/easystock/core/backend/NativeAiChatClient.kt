package org.easystock.core.backend

import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

sealed class AiStreamEvent {
    data class SessionBound(val sessionId: String) : AiStreamEvent()
    data class ReasoningDelta(val delta: String) : AiStreamEvent()
    data class AnswerDelta(val delta: String) : AiStreamEvent()
    data class Status(val text: String) : AiStreamEvent()
    data class Completed(
        val content: String,
        val reasoning: String,
        val promptTokens: Int,
        val completionTokens: Int,
        val totalTokens: Int,
        val model: String,
    ) : AiStreamEvent()

    data class Failed(val message: String) : AiStreamEvent()
}

/**
 * 100% Native Kotlin WebSocket JSON-RPC 2.0 client connecting directly to the
 * embedded Go `/api/v1/ai/ws` endpoint (powered by CloudWeGo Eino ADK + Skills + MCP).
 */
class NativeAiChatClient(
    private val endpointProvider: () -> BackendEndpoint?,
) {
    private val json = Json { ignoreUnknownKeys = true }
    private val wsClient = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .pingInterval(25, TimeUnit.SECONDS)
        .build()

    fun streamPrompt(
        prompt: String,
        existingSessionId: String? = null,
        configurationId: String? = null,
        analysisId: String? = null,
    ): Flow<AiStreamEvent> = callbackFlow {
        val ep = endpointProvider()
        if (ep == null) {
            trySend(AiStreamEvent.Failed("本地投研引擎尚未就绪"))
            close()
            return@callbackFlow
        }

        val wsBase = ep.backendUrl.trimEnd('/')
            .replaceFirst("https://", "wss://")
            .replaceFirst("http://", "ws://")
        val query = buildString {
            append("?token=").append(URLEncoder.encode(ep.token, "UTF-8"))
            if (!configurationId.isNullOrBlank()) {
                append("&configuration_id=").append(URLEncoder.encode(configurationId, "UTF-8"))
            }
        }
        val req = Request.Builder().url("$wsBase/api/v1/ai/ws$query").build()
        val reqCounter = AtomicInteger(1)
        var setupId = ""
        var setupMethod = if (!existingSessionId.isNullOrBlank()) "session.resume" else "session.create"
        var liveSessionId = ""
        val answerAcc = StringBuilder()
        val reasoningAcc = StringBuilder()
        var finished = false

        fun sendRpc(ws: WebSocket, method: String, params: JsonObject): String {
            val id = "m-${reqCounter.getAndIncrement()}"
            val frame = buildJsonObject {
                put("jsonrpc", "2.0")
                put("id", id)
                put("method", method)
                put("params", params)
            }
            ws.send(frame.toString())
            return id
        }

        fun sendSetup(ws: WebSocket, method: String) {
            setupMethod = method
            val params = if (method == "session.resume" && !existingSessionId.isNullOrBlank()) {
                buildJsonObject { put("session_id", existingSessionId) }
            } else {
                buildJsonObject {}
            }
            setupId = sendRpc(ws, method, params)
        }

        val ws = wsClient.newWebSocket(
            req,
            object : WebSocketListener() {
                override fun onMessage(webSocket: WebSocket, text: String) {
                    if (finished) return
                    val frame = runCatching { json.parseToJsonElement(text).jsonObject }.getOrNull() ?: return
                    val id = frame["id"]?.jsonPrimitive?.contentOrNull.orEmpty()
                    val method = frame["method"]?.jsonPrimitive?.contentOrNull.orEmpty()
                    val params = frame["params"] as? JsonObject
                    val eventType = if (method == "event") params?.get("type")?.jsonPrimitive?.contentOrNull.orEmpty() else method
                    val payload = (params?.get("payload") as? JsonObject) ?: params

                    if (eventType == "gateway.ready") {
                        sendSetup(webSocket, setupMethod)
                        return
                    }

                    if (id.isNotBlank() && id == setupId) {
                        val errObj = frame["error"] as? JsonObject
                        if (errObj != null) {
                            val code = errObj["code"]?.jsonPrimitive?.intOrNull ?: 0
                            if (setupMethod == "session.resume" && code == 4007) {
                                sendSetup(webSocket, "session.create")
                                return
                            }
                            finished = true
                            trySend(AiStreamEvent.Failed(errObj["message"]?.jsonPrimitive?.contentOrNull ?: "创建 AI 会话失败"))
                            webSocket.close(1000, "error")
                            close()
                            return
                        }
                        val result = frame["result"] as? JsonObject
                        liveSessionId = result?.get("session_id")?.jsonPrimitive?.contentOrNull.orEmpty()
                        val stored = result?.get("stored_session_id")?.jsonPrimitive?.contentOrNull
                            ?.takeIf { it.isNotBlank() } ?: liveSessionId
                        if (stored.isNotBlank()) trySend(AiStreamEvent.SessionBound(stored))
                        sendRpc(
                            webSocket,
                            "prompt.submit",
                            buildJsonObject {
                                put("session_id", liveSessionId)
                                put("text", prompt)
                                if (!analysisId.isNullOrBlank()) put("analysis_id", analysisId)
                            },
                        )
                        return
                    }

                    when (eventType) {
                        "reasoning.delta" -> {
                            val delta = payload?.get("text")?.jsonPrimitive?.contentOrNull
                                ?: payload?.get("delta")?.jsonPrimitive?.contentOrNull.orEmpty()
                            if (delta.isNotEmpty()) {
                                reasoningAcc.append(delta)
                                trySend(AiStreamEvent.ReasoningDelta(delta))
                            }
                        }

                        "message.delta" -> {
                            val delta = payload?.get("delta")?.jsonPrimitive?.contentOrNull
                                ?: payload?.get("text")?.jsonPrimitive?.contentOrNull.orEmpty()
                            if (delta.isNotEmpty()) {
                                answerAcc.append(delta)
                                trySend(AiStreamEvent.AnswerDelta(delta))
                            }
                        }

                        "tool.start" -> {
                            val name = payload?.get("name")?.jsonPrimitive?.contentOrNull.orEmpty()
                            val label = when (name) {
                                "skill" -> "正在加载专业投研 Skill…"
                                "skill_read_file" -> "正在查阅 Skill 参考资料…"
                                "web_fetch" -> "正在读取公开网页资料…"
                                else -> if (name.isNotBlank()) "正在调用工具 $name…" else "正在调用外部工具…"
                            }
                            trySend(AiStreamEvent.Status(label))
                        }

                        "tool.complete" -> {
                            val name = payload?.get("name")?.jsonPrimitive?.contentOrNull.orEmpty()
                            trySend(AiStreamEvent.Status(if (name.isNotBlank()) "$name 执行完成，继续推理…" else "工具完成，继续推理…"))
                        }

                        "status.update" -> {
                            val msg = payload?.get("text")?.jsonPrimitive?.contentOrNull.orEmpty()
                            if (msg.isNotBlank()) trySend(AiStreamEvent.Status(msg))
                        }

                        "message.complete" -> {
                            finished = true
                            val status = payload?.get("status")?.jsonPrimitive?.contentOrNull.orEmpty()
                            if (status == "error" || status == "failed") {
                                val errMsg = payload?.get("error")?.jsonPrimitive?.contentOrNull
                                    ?: payload?.get("content")?.jsonPrimitive?.contentOrNull
                                    ?: "模型调用失败"
                                trySend(AiStreamEvent.Failed(errMsg))
                            } else {
                                val content = payload?.get("content")?.jsonPrimitive?.contentOrNull
                                    ?.takeIf { it.isNotBlank() } ?: answerAcc.toString()
                                val reasoning = payload?.get("reasoning")?.jsonPrimitive?.contentOrNull
                                    ?.takeIf { it.isNotBlank() } ?: reasoningAcc.toString()
                                val usage = payload?.get("usage") as? JsonObject
                                trySend(
                                    AiStreamEvent.Completed(
                                        content = content.trim(),
                                        reasoning = reasoning.trim(),
                                        promptTokens = usage?.get("prompt_tokens")?.jsonPrimitive?.intOrNull ?: 0,
                                        completionTokens = usage?.get("completion_tokens")?.jsonPrimitive?.intOrNull ?: 0,
                                        totalTokens = usage?.get("total_tokens")?.jsonPrimitive?.intOrNull ?: 0,
                                        model = usage?.get("model")?.jsonPrimitive?.contentOrNull.orEmpty(),
                                    ),
                                )
                            }
                            webSocket.close(1000, "done")
                            close()
                        }

                        "error", "gateway.error", "message.error", "session.error" -> {
                            finished = true
                            val errMsg = payload?.get("message")?.jsonPrimitive?.contentOrNull ?: "AI 引擎返回错误"
                            trySend(AiStreamEvent.Failed(errMsg))
                            webSocket.close(1000, "error")
                            close()
                        }
                    }
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    if (!finished) {
                        finished = true
                        val detail = runCatching { response?.body?.string() }.getOrNull().orEmpty()
                        val msg = if (response?.code == 412) {
                            "请先在「设置 -> 模型与 Eino 引擎」中配置大模型 API Key"
                        } else if (detail.isNotBlank()) {
                            detail.take(180)
                        } else {
                            t.message ?: "无法连接本地 Eino 对话通道"
                        }
                        trySend(AiStreamEvent.Failed(msg))
                        close()
                    }
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    if (!finished) {
                        finished = true
                        close()
                    }
                }
            },
        )

        awaitClose {
            if (!finished && liveSessionId.isNotBlank()) {
                runCatching {
                    sendRpc(ws, "session.interrupt", buildJsonObject { put("session_id", liveSessionId) })
                }
            }
            ws.cancel()
        }
    }
}
