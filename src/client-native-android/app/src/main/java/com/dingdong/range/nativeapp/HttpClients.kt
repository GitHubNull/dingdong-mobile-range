package com.dingdong.range.nativeapp

import android.content.Context
import java.net.InetSocketAddress
import java.security.KeyStore
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.TimeUnit
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.CertificatePinner
import okhttp3.OkHttpClient
import java.net.Proxy as JavaProxy

data class NetConfig(
    val host: String,
    val httpPort: Int,
    val httpsPort: Int,
    val proxyMode: String,
    val proxyHost: String,
    val proxyPort: Int,
    val trustMode: String,
) {
    fun httpUrl(path: String): String = "http://$host:$httpPort$path"
    fun httpsUrl(path: String): String = "https://$host:$httpsPort$path"
    fun wsUrl(path: String): String = "ws://$host:$httpPort$path"
}

object NetModes {
    const val PROXY_SYSTEM = "system"
    const val PROXY_DIRECT = "direct"
    const val PROXY_CUSTOM = "custom"

    const val TRUST_SYSTEM = "system"
    const val TRUST_USER_CA = "user_ca"
    const val TRUST_PIN_CA = "pin_ca"
    const val TRUST_PIN_SPKI = "pin_spki"
    const val TRUST_INSECURE = "insecure"

    val TRUST_LABELS = listOf(
        TRUST_SYSTEM to "system 系统默认（仅系统 CA，不信任用户 CA）",
        TRUST_USER_CA to "user_ca 信任用户+内置CA（装叮咚 CA 后可抓 HTTPS）",
        TRUST_PIN_CA to "pin_ca 绑定内置CA（只信靶场 CA，MITM 必失败）",
        TRUST_PIN_SPKI to "pin_spki 绑定SPKI公钥（公钥哈希不符必失败）",
        TRUST_INSECURE to "insecure 忽略证书错误（TrustAll，MITM 可抓，危险！）",
    )

    fun proxyDesc(mode: String): String = when (mode) {
        PROXY_SYSTEM -> "系统代理 ProxySelector.getDefault()"
        PROXY_DIRECT -> "直连 NO_PROXY（绕过系统代理）"
        PROXY_CUSTOM -> "自定义代理"
        else -> mode
    }
}

// 跨 OkHttpClient 重建共享 Cookie，保证 Cookie 写入与读取按钮可串联测试
class MemoryCookieJar : CookieJar {
    private val store = ConcurrentHashMap<String, MutableList<Cookie>>()

    override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        val list = store.getOrPut(url.host) { mutableListOf() }
        synchronized(list) {
            for (c in cookies) {
                list.removeAll { it.name == c.name }
                list.add(c)
            }
        }
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> {
        val now = System.currentTimeMillis()
        val list = store[url.host] ?: return emptyList()
        return synchronized(list) {
            list.removeAll { it.expiresAt < now }
            list.filter { it.matches(url) }
        }
    }
}

// 依次尝试多个 TrustManager：系统默认 → AndroidCAStore（含用户 CA）→ 靶场内嵌 CA
class CompositeTrustManager(private val delegates: List<X509TrustManager>) : X509TrustManager {
    override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
        var last: CertificateException? = null
        for (tm in delegates) {
            try {
                tm.checkServerTrusted(chain, authType)
                return
            } catch (e: CertificateException) {
                last = e
            }
        }
        throw last ?: CertificateException("无可用 TrustManager 通过校验")
    }

    override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) {
        delegates.first().checkClientTrusted(chain, authType)
    }

    override fun getAcceptedIssuers(): Array<X509Certificate> {
        return delegates.flatMap { it.acceptedIssuers.toList() }.distinct().toTypedArray()
    }
}

object HttpClients {
    val cookieJar = MemoryCookieJar()

    private val trustAllManager = object : X509TrustManager {
        override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) = Unit
        override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) = Unit
        override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
    }

    private fun applySslContext(builder: OkHttpClient.Builder, trustManager: X509TrustManager, keyManagers: Array<javax.net.ssl.KeyManager>? = null) {
        val ctx = SSLContext.getInstance("TLS")
        ctx.init(keyManagers, arrayOf<TrustManager>(trustManager), null)
        builder.sslSocketFactory(ctx.socketFactory, trustManager)
    }

    fun build(
        context: Context,
        config: NetConfig,
        forceNoProxy: Boolean = false,
        mtls: Boolean = false,
    ): OkHttpClient {
        val builder = OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(40, TimeUnit.SECONDS)
            .writeTimeout(30, TimeUnit.SECONDS)
            .cookieJar(cookieJar)

        if (forceNoProxy || config.proxyMode == NetModes.PROXY_DIRECT) {
            builder.proxy(JavaProxy.NO_PROXY)
        } else if (config.proxyMode == NetModes.PROXY_CUSTOM) {
            builder.proxy(JavaProxy(JavaProxy.Type.HTTP, InetSocketAddress(config.proxyHost, config.proxyPort)))
        } else {
            builder.proxySelector(java.net.ProxySelector.getDefault())
        }

        if (mtls) {
            val ks = KeyStore.getInstance("PKCS12")
            context.resources.openRawResource(R.raw.client).use { input ->
                ks.load(input, "range123".toCharArray())
            }
            val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
            kmf.init(ks, "range123".toCharArray())
            val caTm = RangeCerts.rangeCaTrustManager()
            applySslContext(builder, caTm, kmf.keyManagers)
            return builder.build()
        }

        when (config.trustMode) {
            NetModes.TRUST_SYSTEM -> Unit // 使用 OkHttp 默认 TrustManager（仅系统 CA）
            NetModes.TRUST_USER_CA -> {
                val managers = mutableListOf(RangeCerts.systemDefaultTrustManager())
                RangeCerts.androidCaStoreTrustManager()?.let { managers.add(it) }
                managers.add(RangeCerts.rangeCaTrustManager())
                applySslContext(builder, CompositeTrustManager(managers))
            }
            NetModes.TRUST_PIN_CA -> {
                applySslContext(builder, RangeCerts.rangeCaTrustManager())
            }
            NetModes.TRUST_PIN_SPKI -> {
                builder.certificatePinner(
                    CertificatePinner.Builder().add(config.host, RangeCerts.SPKI_PIN).build()
                )
            }
            NetModes.TRUST_INSECURE -> {
                applySslContext(builder, trustAllManager)
                builder.hostnameVerifier(HostnameVerifier { _, _ -> true })
            }
        }
        return builder.build()
    }
}
