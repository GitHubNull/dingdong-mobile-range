# Legal Disclaimer

> 中文版：[法律免责声明](DISCLAIMER.md)
>
> This project (Dingdong Mobile Range, "the Software") is a companion testing range for evaluating
> the traffic-capture capabilities of HTTP(S) interception proxies (such as
> [Dingdong](https://github.com/GitHubNull/rustDingdong)) against mobile clients and a backend server.
> It is released under the GNU Affero General Public License v3.0 (see [LICENSE](LICENSE)).

## 1. Permitted Use

The Software is intended for security researchers and developers conducting traffic-capture validation,
SSL pinning behavior research, mobile security education, and proxy regression testing **on their own
devices or in environments with explicit authorization**. You may ONLY use it to:

- Capture, intercept, and replay traffic between the bundled range server and the bundled test clients
  (or your own test apps) on devices you own or are explicitly authorized to test;
- Compare network behavior across Android (Kotlin), Android WebView (H5 wrapper), Flutter, and future iOS
  stacks under system proxies, explicit proxies, trust-store variations, and mutual TLS;
- Demonstrate proxy interception techniques and diagnose proxy defects.

You MUST NOT use the Software for unauthorized intrusion, traffic hijacking, data theft, bypassing access
controls of third parties, or any activity violating applicable laws. Do not point range clients or
scripts at unauthorized third-party production services.

## 2. Test Certificates, Keys, and Hardcoded Secrets

- All CAs, private keys (`ca.key`, `server.key`, `client.key`), client PKCS12 files, API keys, passwords,
  and HMAC-like salt strings shipped in this repository are **public test fixtures** with zero secrecy.
- **Never** install the range root CA into a production trust store or leave it permanently trusted on a
  daily-driver device. If you temporarily install it on a test device to study MITM capture, remove it
  after testing.

## 3. Network Exposure

- By default the server binds to `0.0.0.0` (ports `18081`, `18443`, `18444`) so physical phones on the
  same LAN can reach it. Anyone on the same network can access the range and its public fixtures.
- Use `-host 127.0.0.1` when testing locally only, and apply host firewall rules on untrusted networks.

## 4. Insecure Client Modes

Clients provide an `insecure` (trust-all certificates) mode strictly for controlled comparison experiments
showing why disabling certificate validation makes MITM capture succeed. Do not copy these implementations
into production applications.

## 5. No Warranty

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND. The authors and contributors are not
liable for any damages, penalties, or legal consequences arising from use of the Software.
