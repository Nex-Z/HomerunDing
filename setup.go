package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Generate machine-specific HTTPS files without copying Windows addresses to a NAS.
func initHTTPS(dir, addr string) error {
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() == nil || ip.IsUnspecified() {
		return fmt.Errorf("请指定本机 IPv4 地址")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return e
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "HomerunDing"}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(1, 0, 0), IPAddresses: []net.IP{ip}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		return e
	}
	raw, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return e
	}
	secret := make([]byte, 24)
	if _, e = rand.Read(secret); e != nil {
		return e
	}
	cfg := remote{Addresses: []string{net.JoinHostPort(addr, "8788")}, Password: base64.RawURLEncoding.EncodeToString(secret)}
	conf, _ := json.MarshalIndent(cfg, "", "  ")
	files := map[string][]byte{"remote.json": conf, "cert.pem": pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), "key.pem": pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})}
	for name := range files {
		if _, e = os.Stat(filepath.Join(dir, name)); !os.IsNotExist(e) {
			return fmt.Errorf("%s 已存在或无法读取，请先备份", name)
		}
	}
	for name, data := range files {
		f, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(data)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	fmt.Printf("https://%s/\n管理员 admin，随机密码在 remote.json 中。\n证书 SHA-256 %x\n", cfg.Addresses[0], sha256.Sum256(der))
	return nil
}
