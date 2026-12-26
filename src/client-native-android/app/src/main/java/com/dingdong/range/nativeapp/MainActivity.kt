package com.dingdong.range.nativeapp

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.Editable
import android.text.InputType
import android.text.TextWatcher
import android.view.View
import android.view.ViewGroup
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.RadioButton
import android.widget.RadioGroup
import android.widget.ScrollView
import android.widget.Spinner
import android.widget.TextView
import android.widget.Toast
import java.security.MessageDigest
import okhttp3.Credentials

class MainActivity : Activity() {
    private val mainHandler = Handler(Looper.getMainLooper())
    private val uiLock = Any()
    private val logBuffer = StringBuilder()

    private lateinit var hostInput: EditText
    private lateinit var httpPortInput: EditText
    private lateinit var httpsPortInput: EditText
    private lateinit var proxyHostInput: EditText
    private lateinit var proxyPortInput: EditText
    private lateinit var proxyGroup: RadioGroup
    private lateinit var proxyStatusTv: TextView
    private lateinit var trustSpinner: Spinner
    private lateinit var trustStatusTv: TextView
    private lateinit var configBody: LinearLayout
    private lateinit var resultScroll: ScrollView
    private lateinit var resultTv: TextView

    private var proxyMode = NetModes.PROXY_SYSTEM
    private var trustMode = NetModes.TRUST_SYSTEM
    private var proxyHostTouched = false
    private lateinit var runner: ScenarioRunner

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.statusBarColor = Color.parseColor("#1F3A5F")
        runner = ScenarioRunner(applicationContext, ::emit)
        buildUi()
        updateStatusViews()
        emit("叮咚靶场-原生 就绪。提示：模拟器默认 10.0.2.2；若本机抓包代理在 127.0.0.1:8080 且模拟器用系统代理，请在 Wi-Fi 或自定义代理填可达的电脑局域网 IP:端口。\n未配置 networkSecurityConfig，targetSdk 35 下 system 模式不信任用户安装的 CA。")
    }

    override fun onDestroy() {
        if (::runner.isInitialized) runner.shutdown()
        super.onDestroy()
    }

    private fun dp(v: Int): Int = (v * resources.displayMetrics.density).toInt()

    private fun roundedBg(color: Int, radiusDp: Int = 6): GradientDrawable {
        return GradientDrawable().apply {
            setColor(color)
            cornerRadius = dp(radiusDp).toFloat()
        }
    }

    private fun label(text: String, size: Float = 12f, color: Int = Color.parseColor("#333333"), bold: Boolean = false): TextView {
        return TextView(this).apply {
            this.text = text
            textSize = size
            setTextColor(color)
            if (bold) setTypeface(null, Typeface.BOLD)
            setPadding(0, dp(2), 0, dp(2))
        }
    }

    private fun input(hintText: String, value: String = "", numeric: Boolean = false, weight: Float = 1f): EditText {
        val lp = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, weight).apply {
            setMargins(dp(2), dp(2), dp(2), dp(2))
        }
        return EditText(this).apply {
            layoutParams = lp
            hint = hintText
            textSize = 13f
            setText(value)
            inputType = if (numeric) InputType.TYPE_CLASS_NUMBER else InputType.TYPE_CLASS_TEXT
            setSingleLine(true)
        }
    }

    private fun row(parent: LinearLayout, vararg views: View): LinearLayout {
        val ll = LinearLayout(this)
        ll.orientation = LinearLayout.HORIZONTAL
        for (v in views) ll.addView(v)
        parent.addView(ll)
        return ll
    }

    private fun buildUi() {
        val root = LinearLayout(this)
        root.orientation = LinearLayout.VERTICAL
        root.setPadding(dp(8), dp(6), dp(8), dp(6))
        root.setBackgroundColor(Color.parseColor("#FFFFFF"))

        // ── 顶部配置面板 ──
        val configPanel = LinearLayout(this)
        configPanel.orientation = LinearLayout.VERTICAL
        configPanel.background = roundedBg(Color.parseColor("#F2F5FA"))
        configPanel.setPadding(dp(8), dp(4), dp(8), dp(6))
        root.addView(configPanel, LinearLayout.LayoutParams(-1, -2))

        val titleRow = LinearLayout(this)
        titleRow.orientation = LinearLayout.HORIZONTAL
        val titleTv = label("叮咚靶场-原生（Kotlin + OkHttp）", 15f, Color.parseColor("#1F3A5F"), true)
        titleRow.addView(titleTv, LinearLayout.LayoutParams(0, -2, 1f))
        val toggleBtn = Button(this).apply { text = "收起配置"; textSize = 11f }
        titleRow.addView(toggleBtn, LinearLayout.LayoutParams(-2, dp(34)))
        configPanel.addView(titleRow)

        configBody = LinearLayout(this)
        configBody.orientation = LinearLayout.VERTICAL
        configPanel.addView(configBody)
        toggleBtn.setOnClickListener {
            val show = configBody.visibility != View.VISIBLE
            configBody.visibility = if (show) View.VISIBLE else View.GONE
            toggleBtn.text = if (show) "收起配置" else "展开配置"
        }

        val row1 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        hostInput = input("Host", "10.0.2.2", weight = 2.2f)
        httpPortInput = input("HTTP端口", "18081", true, 1f)
        httpsPortInput = input("HTTPS端口", "18443", true, 1f)
        row1.addView(hostInput); row1.addView(httpPortInput); row1.addView(httpsPortInput)
        configBody.addView(row1)
        configBody.addView(label("提示：模拟器用 10.0.2.2，真机填电脑局域网 IP（HTTPS 真机直连填证书 SAN 内 IP，如 192.168.31.94）", 10.5f, Color.GRAY))

        proxyGroup = RadioGroup(this)
        proxyGroup.orientation = LinearLayout.HORIZONTAL
        val modes = listOf(NetModes.PROXY_SYSTEM to "系统代理", NetModes.PROXY_DIRECT to "直连 NO_PROXY", NetModes.PROXY_CUSTOM to "自定义代理")
        for ((idx, pair) in modes.withIndex()) {
            val rb = RadioButton(this).apply {
                id = View.generateViewId()
                tag = pair.first
                text = pair.second
                textSize = 12f
                isChecked = idx == 0
            }
            proxyGroup.addView(rb, RadioGroup.LayoutParams(0, -2, 1f))
        }
        configBody.addView(proxyGroup)
        proxyGroup.setOnCheckedChangeListener { group, checkedId ->
            val rb = group.findViewById<RadioButton>(checkedId)
            proxyMode = rb?.tag as? String ?: NetModes.PROXY_SYSTEM
            updateStatusViews()
        }

        val proxyRow = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        proxyHostInput = input("自定义代理 Host（默认同服务器 Host）", hostInput.text.toString(), weight = 2.2f)
        proxyPortInput = input("代理端口", "8080", true, 1f)
        proxyRow.addView(proxyHostInput); proxyRow.addView(proxyPortInput)
        configBody.addView(proxyRow)
        proxyStatusTv = label("", 11.5f, Color.parseColor("#1F3A5F"), true)
        configBody.addView(proxyStatusTv)

        val simpleWatcher = object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
            override fun afterTextChanged(s: Editable?) { updateStatusViews() }
        }
        hostInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {}
            override fun afterTextChanged(s: Editable?) {
                if (!proxyHostTouched) proxyHostInput.setText(s?.toString() ?: "")
                updateStatusViews()
            }
        })
        proxyHostInput.addTextChangedListener(simpleWatcher)
        proxyHostInput.setOnFocusChangeListener { _, hasFocus -> if (hasFocus) proxyHostTouched = true }
        proxyPortInput.addTextChangedListener(simpleWatcher)

        val trustRow = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        val tLabel = label("证书策略：", 12.5f, bold = true)
        trustSpinner = Spinner(this)
        val adapter = ArrayAdapter(this, android.R.layout.simple_spinner_item, NetModes.TRUST_LABELS.map { it.second })
        adapter.setDropDownViewResource(android.R.layout.simple_spinner_dropdown_item)
        trustSpinner.adapter = adapter
        trustRow.addView(tLabel)
        trustRow.addView(trustSpinner, LinearLayout.LayoutParams(0, -2, 1f))
        configBody.addView(trustRow)
        trustSpinner.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(parent: AdapterView<*>?, view: View?, position: Int, id: Long) {
                trustMode = NetModes.TRUST_LABELS[position].first
                updateStatusViews()
            }
            override fun onNothingSelected(parent: AdapterView<*>?) {}
        }
        trustStatusTv = label("", 13f, Color.DKGRAY, true).apply {
            setPadding(dp(6), dp(5), dp(6), dp(5))
        }
        configBody.addView(trustStatusTv)
        configBody.addView(label("说明：未配 networkSecurityConfig，保持 targetSdk 35 默认不信任用户 CA；user_ca 用自定义 TrustManager 加载 AndroidCAStore 显式信任用户 CA。", 10f, Color.GRAY))

        // ── 中部场景按钮（独立 ScrollView） ──
        val btnScroll = ScrollView(this)
        val btnContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(0, dp(4), 0, dp(4))
        }
        btnScroll.addView(btnContainer)
        root.addView(btnScroll, LinearLayout.LayoutParams(-1, 0, 1.05f))
        buildScenarioButtons(btnContainer)

        // ── 底部结果工具条与结果区 ──
        val bar = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        bar.addView(label("结果（长按复制）", 12.5f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, -2, 1f)
        })
        bar.addView(Button(this).apply { text = "清空"; textSize = 11f; setOnClickListener { clearResult() } }, LinearLayout.LayoutParams(-2, dp(34)))
        bar.addView(Button(this).apply { text = "复制"; textSize = 11f; setOnClickListener { copyResult() } }, LinearLayout.LayoutParams(-2, dp(34)))
        root.addView(bar)

        resultScroll = ScrollView(this)
        resultScroll.background = roundedBg(Color.parseColor("#181C22"), 4)
        resultTv = TextView(this).apply {
            setTextColor(Color.parseColor("#E6EDF3"))
            textSize = 11.5f
            typeface = Typeface.MONOSPACE
            setPadding(dp(8), dp(6), dp(8), dp(6))
            setTextIsSelectable(true)
            setOnLongClickListener {
                copyResult()
                true
            }
        }
        resultScroll.addView(resultTv)
        root.addView(resultScroll, LinearLayout.LayoutParams(-1, 0, 1f))

        setContentView(root)
    }

    private fun groupHeader(parent: LinearLayout, text: String, danger: Boolean = false) {
        val tv = TextView(this).apply {
            this.text = text
            textSize = if (danger) 13.5f else 13f
            setTypeface(null, Typeface.BOLD)
            setTextColor(if (danger) Color.parseColor("#B71C1C") else Color.parseColor("#1F3A5F"))
            background = roundedBg(Color.parseColor(if (danger) "#FDECEA" else "#E8EFFA"), 4)
            setPadding(dp(8), dp(5), dp(8), dp(5))
        }
        val lp = LinearLayout.LayoutParams(-1, -2).apply { setMargins(0, dp(8), 0, dp(2)) }
        parent.addView(tv, lp)
    }

    private fun buttonRow(parent: LinearLayout, vararg items: Pair<String, () -> Unit>) {
        val ll = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        for ((text, action) in items) {
            val btn = Button(this).apply {
                this.text = text
                textSize = 11.5f
                isAllCaps = false
                setOnClickListener { action() }
            }
            val lp = LinearLayout.LayoutParams(0, dp(40), 1f).apply { setMargins(dp(2), dp(2), dp(2), dp(2)) }
            ll.addView(btn, lp)
        }
        parent.addView(ll)
    }

    private fun buildScenarioButtons(p: LinearLayout) {
        groupHeader(p, "基础 HTTP / HTTPS 场景（REST 明文走 HTTP 端口）")
        buttonRow(p,
            "健康检查" to { val c = currentConfig(); runner.submit("健康检查") { runner.httpGet(c, "/api/v1/health", label = "健康检查 /api/v1/health") } },
            "场景列表" to { val c = currentConfig(); runner.submit("场景列表") { runner.httpGet(c, "/api/v1/scenarios", label = "场景列表 /api/v1/scenarios", previewChars = 4000) } },
        )
        buttonRow(p,
            "GET echo" to { val c = currentConfig(); runner.submit("GET echo") { runner.httpGet(c, "/api/v1/echo?msg=hello&from=native-android", label = "GET echo") } },
            "POST JSON" to { val c = currentConfig(); runner.submit("POST JSON") { runner.httpMethod(c, "POST", "/api/v1/json/echo", "{\"name\":\"叮咚\",\"emoji\":\"🚀\",\"value\":42,\"items\":[1,2,3],\"nested\":{\"ok\":true}}", "application/json; charset=utf-8", "POST JSON /api/v1/json/echo") } },
            "表单 POST" to { val c = currentConfig(); runner.submit("表单 POST") { runner.httpMethod(c, "POST", "/api/v1/form", "username=admin&password=range123&tag=dingdong", "application/x-www-form-urlencoded", "表单 POST /api/v1/form") } },
        )
        buttonRow(p,
            "PUT echo" to { val c = currentConfig(); runner.submit("PUT") { runner.httpMethod(c, "PUT", "/api/v1/echo?m=put", "put-body-bytes", "text/plain", "PUT echo") } },
            "PATCH echo" to { val c = currentConfig(); runner.submit("PATCH") { runner.httpMethod(c, "PATCH", "/api/v1/echo?m=patch", "patch-body", "text/plain", "PATCH echo") } },
            "DELETE echo" to { val c = currentConfig(); runner.submit("DELETE") { runner.httpMethod(c, "DELETE", "/api/v1/echo?m=delete", null, null, "DELETE echo") } },
        )
        buttonRow(p,
            "文件上传 multipart" to { val c = currentConfig(); runner.submit("上传") { runner.httpUpload(c) } },
            "下载 PNG" to { val c = currentConfig(); runner.submit("下载PNG") { runner.httpDownload(c, "size=512&type=png") } },
            "下载 BIN" to { val c = currentConfig(); runner.submit("下载BIN") { runner.httpDownload(c, "type=bin&size=1024") } },
        )
        buttonRow(p,
            "gzip" to { val c = currentConfig(); runner.submit("gzip") { runner.httpGet(c, "/api/v1/gzip?size=64", label = "gzip /api/v1/gzip", previewChars = 300) } },
            "deflate" to { val c = currentConfig(); runner.submit("deflate") { runner.httpGet(c, "/api/v1/deflate?size=64", label = "deflate /api/v1/deflate", previewChars = 300) } },
            "大响应 2MB" to { val c = currentConfig(); runner.submit("大响应") { runner.httpGet(c, "/api/v1/large?mb=2", label = "大响应 /api/v1/large?mb=2") } },
        )
        buttonRow(p,
            "慢响应 3s" to { val c = currentConfig(); runner.submit("慢响应") { runner.httpGet(c, "/api/v1/slow?ms=3000", label = "慢响应 /api/v1/slow?ms=3000") } },
            "状态码 418" to { val c = currentConfig(); runner.submit("418") { runner.httpGet(c, "/api/v1/status/418", label = "状态码 418") } },
            "状态码 500" to { val c = currentConfig(); runner.submit("500") { runner.httpGet(c, "/api/v1/status/500", label = "状态码 500") } },
        )
        buttonRow(p,
            "重定向链 n=3" to { val c = currentConfig(); runner.submit("重定向") { runner.httpGet(c, "/api/v1/redirect?n=3", label = "重定向链 /api/v1/redirect?n=3") } },
            "Cookie 写入" to { val c = currentConfig(); runner.submit("Cookie写") { runner.httpGet(c, "/api/v1/cookies/set?name=dd_session&value=native-${System.currentTimeMillis()}", label = "Cookie 写入") } },
            "Cookie 读取" to { val c = currentConfig(); runner.submit("Cookie读") { runner.httpGet(c, "/api/v1/cookies", label = "Cookie 读取 /api/v1/cookies") } },
        )
        buttonRow(p,
            "Basic 正确" to { val c = currentConfig(); runner.submit("Basic正确") { runner.httpGet(c, "/api/v1/auth/basic", mapOf("Authorization" to Credentials.basic("admin", "range123")), "Basic 正确认证") } },
            "Basic 错误" to { val c = currentConfig(); runner.submit("Basic错误") { runner.httpGet(c, "/api/v1/auth/basic", mapOf("Authorization" to Credentials.basic("admin", "wrong")), "Basic 错误认证（预期 401）") } },
            "Bearer 认证" to { val c = currentConfig(); runner.submit("Bearer") { runner.httpGet(c, "/api/v1/auth/bearer", mapOf("Authorization" to "Bearer test-range-token"), "Bearer 认证") } },
        )
        buttonRow(p,
            "API Key 认证" to { val c = currentConfig(); runner.submit("APIKey") { runner.httpGet(c, "/api/v1/auth/apikey", mapOf("X-API-Key" to "range-key-123"), "API Key 认证") } },
            "ETag 304" to { runner.runEtag(currentConfig()) },
            "HTTP/2 (HTTPS)" to { val c = currentConfig(); runner.submit("HTTP2") { runner.httpsGet(c, "/api/v1/http2", "HTTP/2 探测（看协议 HTTP_2 或 HTTP_1_1）") } },
        )
        p.addView(label("注：OkHttp 明文 HTTP 端口不自动协商 h2c prior-knowledge，HTTP/2 通过上方 HTTPS :18443 验证。", 10.5f, Color.GRAY))

        groupHeader(p, "WebSocket（OkHttp newWebSocket，应用当前代理与信任策略）")
        buttonRow(p,
            "WS Echo 文本+二进制" to { runner.runWs(currentConfig(), "echo") },
            "WS 子协议协商" to { runner.runWs(currentConfig(), "subprotocol") },
            "WS Chat 房间" to { runner.runWs(currentConfig(), "chat") },
        )
        buttonRow(p,
            "关闭全部 WebSocket" to { runner.closeAllWebSockets() },
        )

        groupHeader(p, "流式响应（逐帧实时追加显示）")
        buttonRow(p,
            "chunked (5×200ms)" to { runner.runChunked(currentConfig()) },
            "SSE (5×300ms)" to { runner.runSse(currentConfig()) },
        )

        groupHeader(p, "反抓包对抗（证书绑定 / 代理检测 / 改包对抗 / mTLS）", danger = true)
        buttonRow(p,
            "当前策略 HTTPS 探测" to {
                val c = currentConfig()
                runner.submit("HTTPS探测") { runner.httpsGet(c, "/api/v1/echo", "当前策略 HTTPS 探测 (trust=${c.trustMode}, proxy=${c.proxyMode})") }
            },
            "无代理直连强刷" to { runner.runDirectNoProxy(currentConfig()) },
        )
        buttonRow(p,
            "proxy-check 普通" to { val c = currentConfig(); runner.submit("proxy-check") { runner.httpGet(c, "/api/v1/anti/proxy-check", label = "proxy-check 不带 block") } },
            "proxy-check block=1" to { val c = currentConfig(); runner.submit("proxy-check block") { runner.httpGet(c, "/api/v1/anti/proxy-check?block=1", label = "proxy-check 带 block=1（检出代理特征则 403）") } },
        )
        buttonRow(p,
            "UA 检测两步对比" to {
                val c = currentConfig()
                runner.submit("UA 检测对比") {
                    runner.httpGet(c, "/api/v1/anti/ua-check", emptyMap(), "UA ①默认 OkHttp UA（预期 403 UA_BLOCKED）")
                    runner.httpGet(c, "/api/v1/anti/ua-check", mapOf("User-Agent" to "DDRange/1.0"), "UA ②自定义 DDRange/1.0（预期 200，叮咚改 UA 可在此观察）")
                }
            },
            "签名头（正确）" to {
                val c = currentConfig()
                runner.submit("签名头") {
                    val token = "tok-${System.currentTimeMillis()}"
                    val sign = sha256Hex("$token|dd-salt")
                    runner.httpGet(c, "/api/v1/anti/header-sign", mapOf("X-Range-Token" to token, "X-Range-Sign" to sign), "签名头正确（Sign=sha256(token|dd-salt)，token=$token）")
                }
            },
        )
        buttonRow(p,
            "签名头（故意错误）" to {
                val c = currentConfig()
                runner.submit("错误签名") {
                    val token = "tok-${System.currentTimeMillis()}"
                    runner.httpGet(c, "/api/v1/anti/header-sign", mapOf("X-Range-Token" to token, "X-Range-Sign" to sha256Hex("wrong|$token")), "故意错误签名（预期 403）")
                }
            },
            "mTLS 双向认证 :18444" to { runner.runMtls(currentConfig()) },
        )

        groupHeader(p, "gRPC（HTTPS :18443 / h2）")
        buttonRow(p,
            "gRPC 验证说明" to { runner.runGrpcInfo(currentConfig()) },
        )
    }

    private fun sha256Hex(text: String): String {
        return MessageDigest.getInstance("SHA-256").digest(text.toByteArray(Charsets.UTF_8))
            .joinToString("") { "%02x".format(it.toInt() and 0xFF) }
    }

    private fun currentConfig(): NetConfig {
        val host = hostInput.text.toString().trim().ifEmpty { "10.0.2.2" }
        return NetConfig(
            host = host,
            httpPort = httpPortInput.text.toString().toIntOrNull() ?: 18081,
            httpsPort = httpsPortInput.text.toString().toIntOrNull() ?: 18443,
            proxyMode = proxyMode,
            proxyHost = proxyHostInput.text.toString().trim().ifEmpty { host },
            proxyPort = proxyPortInput.text.toString().toIntOrNull() ?: 8080,
            trustMode = trustMode,
        )
    }

    private fun updateStatusViews() {
        if (!::proxyStatusTv.isInitialized || !::trustStatusTv.isInitialized) return
        val proxyText = when (proxyMode) {
            NetModes.PROXY_SYSTEM -> "系统代理 ProxySelector.getDefault()"
            NetModes.PROXY_DIRECT -> "直连 NO_PROXY（绕过系统代理，用于测抓包漏包）"
            else -> "自定义代理 ${proxyHostInput.text}:${proxyPortInput.text}"
        }
        proxyStatusTv.text = "当前代理：$proxyText"

        val h = hostInput.text.toString().trim()
        when (trustMode) {
            NetModes.TRUST_SYSTEM -> {
                trustStatusTv.text = "当前证书策略：system 系统默认（仅系统 CA，不信任用户 CA → 未入系统区时叮咚 MITM 握手失败）"
                trustStatusTv.setTextColor(Color.parseColor("#2E7D32"))
                trustStatusTv.setBackgroundColor(Color.parseColor("#E8F5E9"))
            }
            NetModes.TRUST_USER_CA -> {
                trustStatusTv.text = "当前证书策略：user_ca 信任用户+内置CA → 安装叮咚 CA 到用户证书后即可抓 HTTPS"
                trustStatusTv.setTextColor(Color.parseColor("#1565C0"))
                trustStatusTv.setBackgroundColor(Color.parseColor("#E3F2FD"))
            }
            NetModes.TRUST_PIN_CA -> {
                trustStatusTv.text = "当前证书策略：pin_ca 绑定内置CA【警示】只信靶场内嵌 CA，忽略其他 CA → 叮咚 MITM 必握手失败"
                trustStatusTv.setTextColor(Color.parseColor("#B71C1C"))
                trustStatusTv.setBackgroundColor(Color.parseColor("#FFEBEE"))
            }
            NetModes.TRUST_PIN_SPKI -> {
                trustStatusTv.text = "当前证书策略：pin_spki 绑定SPKI公钥【警示】对 $h 校验公钥哈希 → 即使 CA 被信任，代理换证书公钥不符也失败"
                trustStatusTv.setTextColor(Color.parseColor("#B71C1C"))
                trustStatusTv.setBackgroundColor(Color.parseColor("#FFEBEE"))
            }
            NetModes.TRUST_INSECURE -> {
                trustStatusTv.text = "当前证书策略：insecure 忽略证书错误【危险·仅限靶场】TrustAll + 不校验主机名 → 叮咚可直接抓 HTTPS"
                trustStatusTv.setTextColor(Color.parseColor("#B71C1C"))
                trustStatusTv.setBackgroundColor(Color.parseColor("#FFEBEE"))
            }
        }
    }

    private fun emit(text: String) {
        mainHandler.post {
            synchronized(uiLock) {
                logBuffer.append(text).append('\n')
                if (logBuffer.length > 240_000) {
                    logBuffer.delete(0, logBuffer.length - 200_000)
                }
                resultTv.text = logBuffer.toString()
            }
            resultScroll.post { resultScroll.fullScroll(View.FOCUS_DOWN) }
        }
    }

    private fun clearResult() {
        synchronized(uiLock) { logBuffer.setLength(0) }
        resultTv.text = ""
    }

    private fun copyResult() {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
        val text = synchronized(uiLock) { logBuffer.toString() }
        cm.setPrimaryClip(ClipData.newPlainText("DDRangeResult", text))
        Toast.makeText(this, "已复制全部结果到剪贴板", Toast.LENGTH_SHORT).show()
    }
}
