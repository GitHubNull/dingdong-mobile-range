package com.dingdong.range.nativeapp

import android.content.Context
import android.os.Handler
import android.os.Looper
import java.io.ByteArrayInputStream
import java.net.SocketTimeoutException
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.Executors
import java.util.zip.InflaterInputStream
import kotlin.math.min
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString
import okio.ByteString.Companion.toByteString

class ScenarioRunner(
    private val context: Context,
    private val emit: (String) -> Unit,
) {
    private val executor = Executors.newCachedThreadPool()
    private val mainHandler = Handler(Looper.getMainLooper())
    private val wsSockets = CopyOnWriteArrayList<WebSocket>()

    fun submit(label: String, block: () -> Unit) {
        executor.execute {
            try {
                block()
            } catch (t: Throwable) {
                emit("\n[$label] 未捕获异常:\n" + formatError(t))
            }
        }
    }

    fun closeAllWebSockets() {
        val list = wsSockets.toList()
        wsSockets.clear()
        for (ws in list) {
            try {
                ws.close(1000, "user close")
            } catch (_: Throwable) {
            }
        }
        emit("[WS] 已请求关闭全部活动 WebSocket（${list.size} 个）")
    }

    fun shutdown() {
        for (ws in wsSockets) try { ws.cancel() } catch (_: Throwable) {}
        wsSockets.clear()
        executor.shutdownNow()
    }

    fun formatError(t: Throwable): String {
        val lines = StringBuilder()
        var cur: Throwable? = t
        var depth = 0
        while (cur != null && depth < 6) {
            val prefix = if (depth == 0) "" else "  caused by: "
            lines.append(prefix).append(cur.javaClass.name).append(": ").append(cur.message).append('\n')
            cur = cur.cause
            depth++
        }
        val stackTop = t.stackTrace.take(5).joinToString("\n") { "    at $it" }
        return lines.toString().trimEnd() + "\n" + stackTop
    }

    private fun sha256Hex(data: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(data)
        return digest.joinToString("") { "%02x".format(it.toInt() and 0xFF) }
    }

    fun httpGet(cfg: NetConfig, path: String, headers: Map<String, String> = emptyMap(), label: String, previewChars: Int = 2400) {
        val client = HttpClients.build(context, cfg)
        val rb = Request.Builder().url(cfg.httpUrl(path))
        for ((k, v) in headers) rb.header(k, v)
        executeAndReport(label, client, rb.build(), previewChars)
    }

    fun httpsGet(cfg: NetConfig, path: String, label: String) {
        val client = HttpClients.build(context, cfg)
        executeAndReport(label, client, Request.Builder().url(cfg.httpsUrl(path)).build(), 2000)
    }

    fun httpMethod(cfg: NetConfig, method: String, path: String, bodyText: String?, mediaType: String?, label: String) {
        val client = HttpClients.build(context, cfg)
        val body = if (bodyText != null) bodyText.toByteArray(StandardCharsets.UTF_8).toRequestBody(mediaType?.toMediaType()) else null
        val req = Request.Builder().url(cfg.httpUrl(path)).method(method, body).build()
        executeAndReport(label, client, req)
    }

    fun httpUpload(cfg: NetConfig) {
        val client = HttpClients.build(context, cfg)
        val textBytes = "叮咚原生 Android 上传测试内容 ${System.currentTimeMillis()}\n".toByteArray(StandardCharsets.UTF_8)
        val binBytes = ByteArray(512) { (it % 251).toByte() }
        val multipart = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("field1", "native-android")
            .addFormDataPart("file_a", "hello-range.txt", textBytes.toRequestBody("text/plain".toMediaType()))
            .addFormDataPart("file_b", "sample-512.bin", binBytes.toRequestBody("application/octet-stream".toMediaType()))
            .build()
        val req = Request.Builder().url(cfg.httpUrl("/api/v1/upload")).post(multipart).build()
        executeAndReport("文件上传 multipart（2 个程序生成文件）", client, req)
    }

    fun httpDownload(cfg: NetConfig, query: String) {
        val client = HttpClients.build(context, cfg)
        val req = Request.Builder().url(cfg.httpUrl("/api/v1/download?$query")).build()
        val start = System.nanoTime()
        try {
            client.newCall(req).execute().use { resp ->
                val raw = resp.body?.bytes() ?: ByteArray(0)
                val ms = (System.nanoTime() - start) / 1_000_000
                val sha = sha256Hex(raw)
                val serverSha = resp.header("X-Content-SHA256")
                val headHex = raw.take(8).joinToString("") { "%02x".format(it.toInt() and 0xFF) }
                val pngMagic = raw.size >= 8 && raw[0] == 0x89.toByte() && raw[1] == 0x50.toByte() && raw[2] == 0x4E.toByte() && raw[3] == 0x47.toByte()
                emit(
                    "\n=== 文件下载 ?$query ===\n" +
                        "状态: ${resp.code} ${resp.message} | 协议: ${resp.protocol.name} (${resp.protocol}) | 耗时: ${ms} ms\n" +
                        "Content-Type: ${resp.header("Content-Type")} | Content-Disposition: ${resp.header("Content-Disposition")}\n" +
                        "实际字节数: ${raw.size} | 计算 sha256: $sha\n" +
                        "X-Content-SHA256: $serverSha ${if (serverSha != null) "(一致=${serverSha.equals(sha, true)})" else ""}\n" +
                        "前 8 字节 hex: $headHex ${if (pngMagic) "(PNG 文件头校验通过)" else ""}"
                )
            }
        } catch (t: Throwable) {
            emit("\n[文件下载] 失败:\n" + formatError(t))
        }
    }

    fun runEtag(cfg: NetConfig) {
        submit("ETag 304") {
            val client = HttpClients.build(context, cfg)
            val url = cfg.httpUrl("/api/v1/etag")
            client.newCall(Request.Builder().url(url).build()).execute().use { r1 ->
                val etag = r1.header("ETag")
                val body1 = r1.body?.string().orEmpty()
                emit("\n=== ETag 第一次请求 ===\n状态 ${r1.code} | ETag: $etag | body: ${body1.take(300)}")
                val r2req = Request.Builder().url(url).header("If-None-Match", etag ?: "\"dd-range-v1\"").build()
                client.newCall(r2req).execute().use { r2 ->
                    emit("\n=== ETag 第二次请求 If-None-Match: ${r2req.header("If-None-Match")} ===\n状态 ${r2.code} ${r2.message}（预期 304）| body 长度: ${r2.body?.contentLength()}")
                }
            }
        }
    }

    private fun executeAndReport(label: String, client: okhttp3.OkHttpClient, req: Request, previewChars: Int = 2400) {
        val start = System.nanoTime()
        try {
            client.newCall(req).execute().use { resp ->
                val ms = (System.nanoTime() - start) / 1_000_000
                val raw = resp.body?.bytes() ?: ByteArray(0)
                val enc = resp.header("Content-Encoding")
                var note = ""
                val textBytes = if (enc.equals("deflate", ignoreCase = true)) {
                    try {
                        val inflated = InflaterInputStream(ByteArrayInputStream(raw)).readBytes()
                        note = "\n注: Content-Encoding=deflate 为 zlib 流，OkHttp 不自动解压，已用 InflaterInputStream 解压：原始 ${raw.size} B → 解压后 ${inflated.size} B"
                        inflated
                    } catch (e: Exception) {
                        note = "\n注: deflate 解压失败: ${e.message}（下方为原始压缩字节统计）"
                        raw
                    }
                } else raw

                val isTextLike = (resp.header("Content-Type") ?: "application/json").let { ct ->
                    ct.contains("json") || ct.contains("text") || ct.contains("xml") || ct.contains("javascript") || ct.contains("html") || ct.contains("x-www-form-urlencoded")
                } && !req.url.encodedPath.endsWith("/large")

                val bodySection = if (isTextLike) {
                    val s = String(textBytes, StandardCharsets.UTF_8)
                    s.take(previewChars) + if (s.length > previewChars) "\n...（已截断，总字符 ${s.length}）" else ""
                } else {
                    val preview = textBytes.take(120).joinToString("") { b ->
                        val v = b.toInt() and 0xff
                        if (v in 0x20..0x7e) v.toChar().toString() else "\\x%02x".format(v)
                    }
                    "非文本/大响应仅统计不刷全文 | sha256=${sha256Hex(raw)} | 前120字节预览(非ASCII转义): $preview"
                }
                val headerLines = resp.headers.joinToString("\n") { "  ${it.first}: ${it.second}" }
                emit(
                    "\n=== $label ===\n" +
                        "${req.method} ${req.url}\n" +
                        "状态: ${resp.code} ${resp.message} | 协议: ${resp.protocol.name} (${resp.protocol}) | 耗时: ${ms} ms\n" +
                        "响应头 (${resp.headers.size}):\n$headerLines" + note +
                        "\nBody (${raw.size} bytes):\n$bodySection"
                )
            }
        } catch (t: Throwable) {
            val timeoutHint = if (t is SocketTimeoutException) "（超时）" else ""
            emit("\n=== $label ===\n请求失败$timeoutHint ${req.url}\n" + formatError(t))
        }
    }

    fun runChunked(cfg: NetConfig) {
        submit("chunked 流式") {
            val client = HttpClients.build(context, cfg)
            val url = cfg.httpUrl("/api/v1/chunked?chunks=5&interval_ms=200")
            val start = System.nanoTime()
            emit("\n=== chunked 流式 $url ===")
            try {
                client.newCall(Request.Builder().url(url).build()).execute().use { resp ->
                    emit("状态 ${resp.code} | Transfer-Encoding=${resp.header("Transfer-Encoding")} | 协议 ${resp.protocol}")
                    val input = resp.body?.byteStream() ?: return@use
                    val buf = ByteArray(2048)
                    var total = 0
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        total += n
                        val elapsed = (System.nanoTime() - start) / 1_000_000
                        val text = String(buf, 0, n, StandardCharsets.UTF_8).trimEnd()
                        emit("  [+${elapsed}ms] $text")
                    }
                    emit("chunked 读取完毕：共 $total 字节，耗时 ${(System.nanoTime() - start) / 1_000_000} ms")
                }
            } catch (t: Throwable) {
                emit("chunked 异常:\n" + formatError(t))
            }
        }
    }

    fun runSse(cfg: NetConfig) {
        submit("SSE 流式") {
            val client = HttpClients.build(context, cfg)
            val url = cfg.httpUrl("/api/v1/sse?count=5&interval_ms=300")
            val start = System.nanoTime()
            emit("\n=== SSE 流式 $url ===")
            try {
                val req = Request.Builder().url(url).header("Accept", "text/event-stream").header("Cache-Control", "no-cache").build()
                client.newCall(req).execute().use { resp ->
                    emit("状态 ${resp.code} | Content-Type=${resp.header("Content-Type")} | 协议 ${resp.protocol}")
                    val source = resp.body?.source() ?: return@use
                    var events = 0
                    val deadline = System.currentTimeMillis() + 30_000
                    while (events < 5 && System.currentTimeMillis() < deadline) {
                        val line = source.readUtf8Line() ?: break
                        if (line.isNotBlank()) {
                            val elapsed = (System.nanoTime() - start) / 1_000_000
                            emit("  [+${elapsed}ms] $line")
                        }
                        if (line.startsWith("data:")) events++
                    }
                    emit("SSE 完成：读取 $events 个事件，总耗时 ${(System.nanoTime() - start) / 1_000_000} ms")
                }
            } catch (t: Throwable) {
                emit("SSE 异常:\n" + formatError(t))
            }
        }
    }

    fun runWs(cfg: NetConfig, kind: String) {
        submit("WebSocket $kind") {
            val client = HttpClients.build(context, cfg)
            val path = when (kind) {
                "echo" -> "/ws/echo"
                "subprotocol" -> "/ws/subprotocol"
                else -> "/ws/chat?room=native&name=android-${System.currentTimeMillis() % 10000}"
            }
            val url = cfg.wsUrl(path)
            val rb = Request.Builder().url(url)
            if (kind == "subprotocol") {
                rb.header("Sec-WebSocket-Protocol", "dd.proto.v2, dd.proto.v1")
            }
            emit("\n=== WebSocket 连接 $url (proxy=${cfg.proxyMode}, trust=${cfg.trustMode}) ===")
            val selfRef = arrayOfNulls<WebSocket>(1)
            val closeTask = Runnable {
                selfRef[0]?.close(1000, "auto close after timeout")
            }
            val listener = object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    emit("[WS onOpen] HTTP ${response.code} | 响应选中子协议头 Sec-WebSocket-Protocol=${response.header("Sec-WebSocket-Protocol")} | 协议=${response.protocol.name}")
                    when (kind) {
                        "echo" -> {
                            val textMsg = "hello native ws ${System.currentTimeMillis()}"
                            webSocket.send(textMsg)
                            emit("[WS 发送文本] $textMsg")
                            val bin: ByteString = byteArrayOf(0x00, 0x01, 0x7F, 0xFF.toByte(), 0x42).toByteString()
                            webSocket.send(bin)
                            emit("[WS 发送二进制] 5 bytes")
                            val info = "{\"op\":\"info\"}"
                            webSocket.send(info)
                            emit("[WS 发送文本] $info")
                            mainHandler.postDelayed({ webSocket.close(1000, "echo done") }, 6000)
                        }
                        "chat" -> {
                            mainHandler.postDelayed({
                                val msg = "来自原生 Android 的聊天消息 ${System.currentTimeMillis() % 100000}"
                                webSocket.send(msg)
                                emit("[WS 发送聊天文本] $msg")
                            }, 800)
                            mainHandler.postDelayed({ webSocket.close(1000, "chat done") }, 7000)
                        }
                        else -> {
                            mainHandler.postDelayed({ webSocket.close(1000, "subprotocol done") }, 5000)
                        }
                    }
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    emit("[WS 收到文本帧] $text")
                }

                override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
                    emit("[WS 收到二进制帧] ${bytes.size} bytes, hex=${bytes.substring(0, min(32, bytes.size.toInt())).hex()}")
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    emit("[WS onClosing] code=$code reason=$reason")
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    wsSockets.remove(webSocket)
                    emit("[WS onClosed] code=$code reason=$reason")
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    wsSockets.remove(webSocket)
                    emit("[WS onFailure] http=${response?.code}\n" + formatError(t))
                }
            }
            val socket = client.newWebSocket(rb.build(), listener)
            selfRef[0] = socket
            wsSockets.add(socket)
            mainHandler.postDelayed(closeTask, 10_000)
        }
    }

    fun runMtls(cfg: NetConfig) {
        submit("mTLS") {
            emit("\n=== mTLS 双向认证请求开始 (proxy=${cfg.proxyMode}) ===")
            val url = "https://${cfg.host}:$MTLS_PORT/api/v1/anti/mtls-info"
            try {
                val client = HttpClients.build(context, cfg, mtls = true)
                executeAndReport("mTLS 双向认证（client.p12 证书 CN=dd-range-client）", client, Request.Builder().url(url).build())
            } catch (t: Throwable) {
                emit("mTLS 失败:\n" + formatError(t))
            }
        }
    }

    fun runDirectNoProxy(cfg: NetConfig) {
        submit("无代理直连强刷") {
            val client = HttpClients.build(context, cfg, forceNoProxy = true)
            val req = Request.Builder().url(cfg.httpUrl("/api/v1/echo?mode=noproxy")).build()
            executeAndReport("无代理直连强刷 NO_PROXY（忽略代理开关，用于对比漏包）", client, req)
        }
    }

    fun runGrpcInfo(cfg: NetConfig) {
        emit(
            "\n=== gRPC 说明（不内置 protobuf 生成链） ===\n" +
                "原生端未引入 protobuf/gRPC 依赖；gRPC 服务仅在 HTTPS :18443 提供（ALPN h2）：\n" +
                "  服务: dd.range.v1.Range（Echo / ServerStream / ClientStream / BidiStream）+ grpc.health.v1.Health\n" +
                "命令行验证示例：\n" +
                "  grpcurl -insecure -d '{\"message\":\"hello grpc\"}' ${cfg.host}:18443 dd.range.v1.Range/Echo\n" +
                "  grpcurl -insecure -d '{\"count\":5,\"interval_ms\":200,\"prefix\":\"tick\"}' ${cfg.host}:18443 dd.range.v1.Range/ServerStream\n" +
                "  过叮咚代理测试时把 grpcurl 请求经 -proxy 或代理转发指向叮咚监听端口，并观察 h2 帧是否可解。"
        )
    }

    companion object {
        const val MTLS_PORT = 18444
    }
}
