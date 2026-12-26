package com.dingdong.range.webview

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Typeface
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.WindowInsets
import android.webkit.ConsoleMessage
import android.webkit.SslErrorHandler
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.CheckBox
import android.widget.EditText
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import okhttp3.OkHttpClient
import okhttp3.Request
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

class MainActivity : ComponentActivity() {
    private lateinit var toolbarBody: LinearLayout
    private lateinit var collapseButton: Button
    private lateinit var statusText: TextView
    private lateinit var logScroll: ScrollView
    private lateinit var logText: TextView
    private lateinit var hostInput: EditText
    private lateinit var httpPortInput: EditText
    private lateinit var httpsPortInput: EditText
    private lateinit var allowSslCheck: CheckBox
    private lateinit var allowMixedCheck: CheckBox
    private lateinit var webView: WebView

    private val mainHandler = Handler(Looper.getMainLooper())
    private val ioExecutor = Executors.newSingleThreadExecutor()
    private val timeFormat = SimpleDateFormat("HH:mm:ss", Locale.US)
    private val logLines = ArrayDeque<String>()
    private val logLock = Any()
    private var filePathCallback: ValueCallback<Array<Uri>>? = null

    private val okHttpClient by lazy {
        OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(20, TimeUnit.SECONDS)
            .writeTimeout(20, TimeUnit.SECONDS)
            .build()
    }

    private lateinit var fileChooserLauncher: ActivityResultLauncher<Intent>

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WebView.setWebContentsDebuggingEnabled(true)
        fileChooserLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val callback = filePathCallback
            filePathCallback = null
            val uris = WebChromeClient.FileChooserParams.parseResult(result.resultCode, result.data)
                ?: result.data?.data?.let { arrayOf(it) }
            callback?.onReceiveValue(if (result.resultCode == RESULT_OK) uris else null)
            appendLog("文件选择回调：${uris?.joinToString { it.toString() } ?: "取消/无文件"}")
        }

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.WHITE)
        }
        root.setOnApplyWindowInsetsListener { view, insets: WindowInsets ->
            view.setPadding(0, insets.systemWindowInsetTop, 0, insets.systemWindowInsetBottom)
            insets
        }
        root.addView(buildToolbar())

        webView = WebView(this)
        configureWebView(webView)
        root.addView(webView, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f))
        setContentView(root)
        root.requestApplyInsets()
        loadHttp()
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun configureWebView(view: WebView) {
        view.settings.javaScriptEnabled = true
        view.settings.domStorageEnabled = true
        view.settings.mediaPlaybackRequiresUserGesture = false
        view.settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
        view.settings.useWideViewPort = true
        view.settings.loadWithOverviewMode = true

        view.webViewClient = object : WebViewClient() {
            override fun onReceivedSslError(view: WebView?, handler: SslErrorHandler, error: SslError?) {
                if (allowSslCheck.isChecked) {
                    appendLog("已忽略 SSL 错误继续加载（handler.proceed）：${error?.url ?: ""}，${error ?: ""}")
                    handler.proceed()
                } else {
                    appendLog("SSL 证书错误已拦截（handler.cancel）：${error?.url ?: ""}，${error ?: ""}")
                    handler.cancel()
                }
            }

            override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
                updateStatus("加载中：$url")
            }

            override fun onPageFinished(view: WebView?, url: String?) {
                updateStatus("已加载：$url")
            }

            override fun onReceivedError(view: WebView?, request: WebResourceRequest?, error: WebResourceError?) {
                if (request?.isForMainFrame != false) {
                    val msg = "主框架加载失败：${error?.description}（code=${error?.errorCode}）url=${request?.url}"
                    updateStatus(msg)
                    appendLog(msg)
                }
            }
        }

        view.webChromeClient = object : WebChromeClient() {
            override fun onConsoleMessage(consoleMessage: ConsoleMessage?): Boolean {
                if (consoleMessage != null) {
                    appendLog("console[${consoleMessage.messageLevel()}] ${consoleMessage.message()} (${consoleMessage.sourceId()}:${consoleMessage.lineNumber()})")
                }
                return true
            }

            override fun onShowFileChooser(
                webView: WebView?,
                filePathCallback: ValueCallback<Array<Uri>>?,
                fileChooserParams: FileChooserParams?
            ): Boolean {
                this@MainActivity.filePathCallback?.onReceiveValue(null)
                this@MainActivity.filePathCallback = filePathCallback
                val intent = try {
                    fileChooserParams?.createIntent() ?: defaultFileIntent()
                } catch (e: Exception) {
                    defaultFileIntent()
                }
                return try {
                    fileChooserLauncher.launch(intent)
                    true
                } catch (e: ActivityNotFoundException) {
                    this@MainActivity.filePathCallback?.onReceiveValue(null)
                    this@MainActivity.filePathCallback = null
                    appendLog("无法打开系统文件选择器：${e.message}")
                    false
                }
            }
        }
    }

    private fun defaultFileIntent(): Intent = Intent(Intent.ACTION_GET_CONTENT).apply {
        addCategory(Intent.CATEGORY_OPENABLE)
        type = "*/*"
    }

    private fun buildToolbar(): View {
        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.rgb(245, 247, 250))
            setPadding(dp(6), dp(4), dp(6), dp(4))
        }
        toolbarBody = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            visibility = View.VISIBLE
        }

        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        header.addView(TextView(this).apply {
            text = "叮咚靶场-WebView"
            textSize = 13f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.rgb(30, 41, 59))
        }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
        header.addView(compactButton("版本") { showWebViewVersion() })
        header.addView(compactButton("日志") { toggleLog() })
        collapseButton = compactButton("收起") {
            val expanded = toolbarBody.visibility != View.VISIBLE
            toolbarBody.visibility = if (expanded) View.VISIBLE else View.GONE
            collapseButton.text = if (expanded) "收起" else "展开"
        }
        header.addView(collapseButton)
        bar.addView(header)

        val hostRow = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        hostRow.addView(label("Host"))
        hostInput = editText("10.0.2.2", "10.0.2.2")
        hostRow.addView(hostInput, LinearLayout.LayoutParams(0, dp(38), 1f))
        hostRow.addView(label("HTTP"))
        httpPortInput = editText("18081", "18081", number = true)
        hostRow.addView(httpPortInput, LinearLayout.LayoutParams(dp(68), dp(38)))
        hostRow.addView(label("HTTPS"))
        httpsPortInput = editText("18443", "18443", number = true)
        hostRow.addView(httpsPortInput, LinearLayout.LayoutParams(dp(68), dp(38)))
        toolbarBody.addView(hostRow)

        toolbarBody.addView(scrollRow(listOf(
            "加载 HTTP" to { loadHttp() },
            "加载 HTTPS" to { loadHttps() },
            "重载" to { webView.reload(); appendLog("WebView 重载当前页") },
            "回退" to { if (webView.canGoBack()) webView.goBack() else appendLog("WebView 无历史可回退") },
            "清空结果" to { clearResults() }
        )))

        val switchRow = scrollRow(emptyList())
        val switchInner = switchRow.getChildAt(0) as LinearLayout
        allowSslCheck = CheckBox(this).apply {
            text = "允许 SSL 错误"
            textSize = 12f
            isChecked = false
            setOnCheckedChangeListener { _, checked ->
                appendLog("允许 SSL 错误开关：${if (checked) "开启（SSL 错误将 proceed）" else "关闭（SSL 错误将 cancel）"}")
            }
        }
        switchInner.addView(allowSslCheck)
        allowMixedCheck = CheckBox(this).apply {
            text = "允许混合内容"
            textSize = 12f
            isChecked = false
            setOnCheckedChangeListener { _, checked ->
                webView.settings.mixedContentMode = if (checked) WebSettings.MIXED_CONTENT_ALWAYS_ALLOW else WebSettings.MIXED_CONTENT_NEVER_ALLOW
                appendLog("混合内容模式：${if (checked) "MIXED_CONTENT_ALWAYS_ALLOW" else "MIXED_CONTENT_NEVER_ALLOW"}")
            }
        }
        switchInner.addView(allowMixedCheck)
        switchInner.addView(compactButton("代理说明") {
            val msg = "WebView 代理由系统 http_proxy / Wi-Fi 代理控制，App 内不改代理；已开启 WebContentsDebugging，可用 chrome://inspect 对比 OkHttp 与 WebView 代理差异。"
            Toast.makeText(this, msg, Toast.LENGTH_LONG).show()
            appendLog(msg)
        })
        toolbarBody.addView(switchRow)

        toolbarBody.addView(scrollRow(listOf(
            "原生 OkHttp 对比请求" to { runOkHttpCompare() },
            "网页注入测试" to { runInjectedFetch() },
            "WebView 版本信息" to { showWebViewVersion() }
        )))
        bar.addView(toolbarBody)

        statusText = TextView(this).apply {
            textSize = 11f
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
            setTextColor(Color.rgb(51, 65, 85))
            setPadding(0, dp(2), 0, dp(2))
            setOnClickListener { toggleLog() }
        }
        bar.addView(statusText)

        logText = TextView(this).apply {
            textSize = 10.5f
            typeface = Typeface.MONOSPACE
            setTextColor(Color.rgb(15, 23, 42))
            setTextIsSelectable(true)
            setPadding(dp(6), dp(4), dp(6), dp(4))
        }
        logScroll = ScrollView(this).apply {
            background = android.graphics.drawable.ColorDrawable(Color.rgb(241, 245, 249))
            addView(logText, android.widget.FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))
        }
        bar.addView(logScroll, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, dp(104)))
        return bar
    }

    private fun scrollRow(items: List<Pair<String, () -> Unit>>): HorizontalScrollView {
        val inner = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        items.forEach { (title, action) -> inner.addView(compactButton(title, action)) }
        return HorizontalScrollView(this).apply {
            isHorizontalScrollBarEnabled = false
            addView(inner)
        }
    }

    private fun compactButton(title: String, action: () -> Unit): Button = Button(this).apply {
        text = title
        textSize = 11f
        minHeight = 0
        minimumHeight = 0
        minWidth = 0
        minimumWidth = 0
        setPadding(dp(8), 0, dp(8), 0)
        setOnClickListener { action() }
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, dp(34)).apply { marginEnd = dp(4) }
    }

    private fun label(text: String): TextView = TextView(this).apply {
        this.text = text
        textSize = 10f
        setPadding(dp(3), 0, dp(2), 0)
        gravity = Gravity.CENTER_VERTICAL
    }

    private fun editText(value: String, hintText: String, number: Boolean = false): EditText = EditText(this).apply {
        setText(value)
        hint = hintText
        textSize = 12f
        isSingleLine = true
        inputType = if (number) android.text.InputType.TYPE_CLASS_NUMBER else android.text.InputType.TYPE_CLASS_TEXT or android.text.InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
    }

    private fun dp(value: Int): Int = (value * resources.displayMetrics.density + 0.5f).toInt()

    private fun normalizedHost(): String = hostInput.text.toString().trim()

    private fun formatHost(host: String): String = if (host.contains(':') && !host.startsWith("[")) "[$host]" else host

    private fun baseUrl(https: Boolean): String? {
        val rawHost = normalizedHost()
        val port = (if (https) httpsPortInput.text.toString() else httpPortInput.text.toString()).toIntOrNull()
        if (rawHost.isEmpty() || port == null || port !in 1..65535) {
            Toast.makeText(this, "请检查 Host 与端口（1-65535）", Toast.LENGTH_SHORT).show()
            return null
        }
        return "${if (https) "https" else "http"}://${formatHost(rawHost)}:$port/"
    }

    private fun loadHttp() = baseUrl(false)?.let { url ->
        appendLog("WebView 加载：$url（mixedContent=${webView.settings.mixedContentMode}，allowSsl=${allowSslCheck.isChecked}）")
        webView.loadUrl(url)
    }

    private fun loadHttps() = baseUrl(true)?.let { url ->
        appendLog("WebView 加载：$url（mixedContent=${webView.settings.mixedContentMode}，allowSsl=${allowSslCheck.isChecked}）")
        webView.loadUrl(url)
    }

    private fun runOkHttpCompare() {
        val host = normalizedHost()
        val port = httpPortInput.text.toString().toIntOrNull()
        if (host.isEmpty() || port == null || port !in 1..65535) {
            Toast.makeText(this, "请检查 Host 与 HTTP 端口", Toast.LENGTH_SHORT).show()
            return
        }
        val url = "http://${formatHost(host)}:$port/api/v1/echo?from=webview-okhttp-compare"
        appendLog("OkHttp 对比开始：GET $url\nJava ProxySelector=${java.net.ProxySelector.getDefault()}，http.proxyHost=${System.getProperty("http.proxyHost") ?: "(空)"}，http.proxyPort=${System.getProperty("http.proxyPort") ?: "(空)"}")
        ioExecutor.execute {
            val output = try {
                okHttpClient.newCall(Request.Builder().url(url).get().build()).execute().use { response ->
                    val body = response.body?.string().orEmpty()
                    val preview = body.take(1000)
                    buildString {
                        append("OkHttp 状态码：${response.code} ${response.message}，协议=${response.protocol}\n")
                        append("响应头：\n").append(response.headers).append('\n')
                        append("响应体前 ${preview.length}/${body.length} 字符：\n").append(preview)
                    }
                }
            } catch (e: Exception) {
                "OkHttp 请求失败：${e.javaClass.simpleName}: ${e.message}"
            }
            mainHandler.post { appendLog(output) }
        }
    }

    private fun runInjectedFetch() {
        val js = """
            (async () => {
              try {
                const r = await fetch('/api/v1/echo?from=evaluateJavascript', { cache: 'no-store' });
                const t = await r.text();
                const out = 'HTTP ' + r.status + '\n' + t.slice(0, 1000);
                console.log('[网页注入测试]', out);
                return out;
              } catch (e) {
                const err = '注入 fetch 失败: ' + e;
                console.error('[网页注入测试]', err);
                return err;
              }
            })()
        """.trimIndent()
        appendLog("执行网页注入 fetch('/api/v1/echo?from=evaluateJavascript')…")
        webView.evaluateJavascript(js) { value ->
            appendLog("evaluateJavascript 返回：${value?.take(1500) ?: "null"}")
        }
    }

    private fun showWebViewVersion() {
        val info = try {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                val pkg = WebView.getCurrentWebViewPackage()
                if (pkg != null) "包名=${pkg.packageName}\n版本=${pkg.versionName}（versionCode=${if (Build.VERSION.SDK_INT >= 28) pkg.longVersionCode else pkg.versionCode}）" else "WebView.getCurrentWebViewPackage() 返回 null"
            } else {
                packageManager.getPackageInfo("com.google.android.webview", 0).let { "包名=${it.packageName}\n版本=${it.versionName}" }
            }
        } catch (e: Exception) {
            "读取 WebView 包信息失败：${e.message}\nUA=${webView.settings.userAgentString}"
        }
        Toast.makeText(this, info, Toast.LENGTH_LONG).show()
        appendLog("WebView 版本信息：\n$info")
    }

    private fun clearResults() {
        synchronized(logLock) { logLines.clear() }
        logText.text = ""
        updateStatus("结果已清空（当前页：${webView.url ?: "无"}）")
    }

    private fun toggleLog() {
        logScroll.visibility = if (logScroll.visibility == View.VISIBLE) View.GONE else View.VISIBLE
    }

    private fun updateStatus(text: String) {
        runOnUiThread { statusText.text = text }
    }

    private fun appendLog(text: String) {
        val line = "[${timeFormat.format(Date())}] $text"
        synchronized(logLock) {
            logLines.addLast(line)
            while (logLines.size > 80) logLines.removeFirst()
            val snapshot = logLines.joinToString("\n")
            runOnUiThread {
                logText.text = snapshot
                logScroll.post { logScroll.fullScroll(View.FOCUS_DOWN) }
            }
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        if (::webView.isInitialized && webView.canGoBack()) webView.goBack() else super.onBackPressed()
    }

    override fun onDestroy() {
        filePathCallback?.onReceiveValue(null)
        filePathCallback = null
        if (::webView.isInitialized) {
            (webView.parent as? ViewGroup)?.removeView(webView)
            webView.stopLoading()
            webView.destroy()
        }
        okHttpClient.dispatcher.cancelAll()
        ioExecutor.shutdownNow()
        super.onDestroy()
    }
}
