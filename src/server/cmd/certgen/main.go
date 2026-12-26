package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func writePEM(path, typ string, der []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return pem.Encode(f, &pem.Block{Type: typ, Bytes: der})
}

func keyPEM(path string, key *ecdsa.PrivateKey) error {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	return writePEM(path, "EC PRIVATE KEY", der)
}

func spkiPin(der []byte) (string, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return "sha256/" + base64.StdEncoding.EncodeToString(sum[:]), nil
}

func main() {
	out := flag.String("out", "", "输出目录（默认 <repo>/src/shared/certs）")
	extraIPs := flag.String("ips", "", "额外 SAN IP，逗号分隔（如局域网 IP）")
	reuseCA := flag.Bool("reuse-ca", false, "复用已有 CA/私钥，仅按新 SAN 重签证书（保持内嵌 CA 与 pin 不变）")
	flag.Parse()

	dir := *out
	if dir == "" {
		cwd, _ := os.Getwd()
		for d := cwd; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "AGENTS.md")); err == nil || filepath.Dir(d) == d {
				dir = filepath.Join(d, "src", "shared", "certs")
				break
			}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}

	var caDER []byte
	var caCert *x509.Certificate
	var caKey *ecdsa.PrivateKey
	if *reuseCA {
		caPEM, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
		if err != nil {
			panic(err)
		}
		caBlock, _ := pem.Decode(caPEM)
		caDER = caBlock.Bytes
		caCert, err = x509.ParseCertificate(caDER)
		if err != nil {
			panic(err)
		}
		caKey = loadECKey(filepath.Join(dir, "ca.key"))
	} else {
		var err error
		caKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		caTpl := &x509.Certificate{
			SerialNumber:          big.NewInt(1),
			Subject:               pkix.Name{CommonName: "DingdongMobileRangeCA", Organization: []string{"Dingdong Security Lab"}},
			NotBefore:             time.Now().Add(-24 * time.Hour),
			NotAfter:              time.Now().AddDate(10, 0, 0),
			IsCA:                  true,
			BasicConstraintsValid: true,
			KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		}
		caDER, err = x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
		if err != nil {
			panic(err)
		}
		caCert, _ = x509.ParseCertificate(caDER)
	}

	var srvKey, cliKey *ecdsa.PrivateKey
	if *reuseCA {
		srvKey = loadECKey(filepath.Join(dir, "server.key"))
		cliKey = loadECKey(filepath.Join(dir, "client.key"))
	} else {
		srvKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		cliKey, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	ipSet := map[string]net.IP{
		"127.0.0.1": net.ParseIP("127.0.0.1"),
	}
	for _, s := range []string{"::1", "10.0.2.2"} {
		ip := net.ParseIP(s)
		ipSet[ip.String()] = ip
	}
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			ipSet[ipNet.IP.String()] = ipNet.IP
		}
	}
	for _, s := range strings.Split(*extraIPs, ",") {
		s = strings.TrimSpace(s)
		if ip := net.ParseIP(s); ip != nil {
			ipSet[ip.String()] = ip
		}
	}
	var ips []net.IP
	for _, ip := range ipSet {
		ips = append(ips, ip)
	}
	srvTpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "localhost", Organization: []string{"Dingdong Security Lab"}},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(5, 0, 0),
		DNSNames:     []string{"localhost", "dingdong-range.local"},
		IPAddresses:  ips,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	srvDER, err := x509.CreateCertificate(rand.Reader, srvTpl, caCert, &srvKey.PublicKey, caKey)
	if err != nil {
		panic(err)
	}

	cliTpl := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "dd-range-client", Organization: []string{"Dingdong Security Lab"}},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(5, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	cliDER, err := x509.CreateCertificate(rand.Reader, cliTpl, caCert, &cliKey.PublicKey, caKey)
	if err != nil {
		panic(err)
	}

	for path, data := range map[string][]byte{
		filepath.Join(dir, "ca.crt"):     caDER,
		filepath.Join(dir, "server.crt"): srvDER,
		filepath.Join(dir, "client.crt"): cliDER,
	} {
		if err := writePEM(path, "CERTIFICATE", data); err != nil {
			panic(err)
		}
	}
	for path, key := range map[string]*ecdsa.PrivateKey{
		filepath.Join(dir, "ca.key"):     caKey,
		filepath.Join(dir, "server.key"): srvKey,
		filepath.Join(dir, "client.key"): cliKey,
	} {
		if err := keyPEM(path, key); err != nil {
			panic(err)
		}
	}

	pin, err := spkiPin(srvDER)
	if err != nil {
		panic(err)
	}
	os.WriteFile(filepath.Join(dir, "pins.txt"), []byte(pin+"\n"), 0o644)
	fmt.Printf("certs written to %s\npin: %s\n", dir, pin)
}

func loadECKey(path string) *ecdsa.PrivateKey {
	b, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	blk, _ := pem.Decode(b)
	key, err := x509.ParseECPrivateKey(blk.Bytes)
	if err != nil {
		panic(err)
	}
	return key
}
