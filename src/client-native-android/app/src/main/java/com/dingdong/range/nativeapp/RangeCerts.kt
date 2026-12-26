package com.dingdong.range.nativeapp

import java.io.ByteArrayInputStream
import java.security.KeyStore
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

object RangeCerts {
    // 内嵌 CA PEM 常量（与 src/shared/certs/ca.crt 一致），避免资源编码差异
    val CA_PEM: String = """
-----BEGIN CERTIFICATE-----
MIIBsDCCAVegAwIBAgIBATAKBggqhkjOPQQDAjBAMR4wHAYDVQQKExVEaW5nZG9u
ZyBTZWN1cml0eSBMYWIxHjAcBgNVBAMTFURpbmdkb25nTW9iaWxlUmFuZ2VDQTAe
Fw0yNjEyMjUwNjI3MzNaFw0zNjEyMjYwNjI3MzNaMEAxHjAcBgNVBAoTFURpbmdk
b25nIFNlY3VyaXR5IExhYjEeMBwGA1UEAxMVRGluZ2RvbmdNb2JpbGVSYW5nZUNB
MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEa+QTkLPZQxGBXRPU8C8m3alTtP5o
uZJpwo7Pu1Yck2Id7rmJCDlj4tnBGEFA96j5rarFb7jET/rAwImvUJr/gaNCMEAw
DgYDVR0PAQH/BAQDAgGGMA8GA1UdEwEB/wQFMAMBAf8wHQYDVR0OBBYEFDFPsgal
Gyh4kWsT4ybgcChi3EAXMAoGCCqGSM49BAMCA0cAMEQCICIUnTxQUuuy+my7NMJL
kfrg5qpcZWf/aq68ymUG6hRFAiAmSuBdJO/itTdiE/34KxAUHzSq2EY4e9+otLMX
OycMhQ==
-----END CERTIFICATE-----
""".trimIndent()

    // src/shared/certs/pins.txt 中的服务端证书 SPKI pin
    const val SPKI_PIN: String = "sha256/BKSSaJcu4FTGCsSqxNGmO7XGMqKbZA9Ht4FD6TPtDiU="

    fun caCertificate(): X509Certificate {
        val factory = CertificateFactory.getInstance("X.509")
        return factory.generateCertificate(ByteArrayInputStream(CA_PEM.toByteArray(Charsets.UTF_8))) as X509Certificate
    }

    private fun trustManagersOf(ks: KeyStore?): List<X509TrustManager> {
        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        tmf.init(ks)
        return tmf.trustManagers.filterIsInstance<X509TrustManager>()
    }

    fun systemDefaultTrustManager(): X509TrustManager = trustManagersOf(null).first()

    // 只信任靶场内嵌根 CA 的 TrustManager（pin_ca / mTLS 服务端校验用）
    fun rangeCaTrustManager(): X509TrustManager {
        val ks = KeyStore.getInstance(KeyStore.getDefaultType())
        ks.load(null, null)
        ks.setCertificateEntry("dd-range-ca", caCertificate())
        return trustManagersOf(ks).first()
    }

    // AndroidCAStore 读取系统证书目录与用户证书目录（cacerts-added），
    // 不受 App targetSdk 的 networkSecurityConfig 限制，是自定义 TrustManager 信任用户 CA 的标准方式。
    fun androidCaStoreTrustManager(): X509TrustManager? {
        return try {
            val ks = KeyStore.getInstance("AndroidCAStore")
            ks.load(null, null)
            trustManagersOf(ks).firstOrNull()
        } catch (_: Throwable) {
            null
        }
    }
}
