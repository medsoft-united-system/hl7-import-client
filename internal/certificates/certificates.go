package certificates

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Paths struct{ Key, CSR string }

func writeNew(name string, data []byte, mode os.FileMode) error {
	f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return errors.New("Не удалось создать файл; существующие файлы не перезаписываются.")
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(name)
		}
	}()
	if _, e = f.Write(data); e != nil {
		return errors.New("Ошибка записи файла.")
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	ok = true
	return nil
}
func CreateCSR(dir, cn string) (Paths, error) {
	var result Paths
	cn = strings.TrimSpace(cn)
	if cn == "" || len(cn) > 128 || strings.ContainsAny(cn, "\x00\r\n") {
		return result, errors.New("Укажите имя сервисного аккаунта (CN), до 128 байт.")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return result, errors.New("Не удалось создать каталог сертификата.")
	}
	result = Paths{Key: filepath.Join(dir, "client.key"), CSR: filepath.Join(dir, "client.csr")}
	if _, e := os.Lstat(result.CSR); !os.IsNotExist(e) {
		return result, errors.New("CSR уже существует или недоступен.")
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return result, e
	}
	keyDER, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return result, e
	}
	csr, e := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: cn}}, key)
	if e != nil {
		return result, e
	}
	if e = writeNew(result.Key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); e != nil {
		return result, e
	}
	if e = writeNew(result.CSR, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}), 0644); e != nil {
		os.Remove(result.Key)
		return result, e
	}
	return result, nil
}
func readPEM(name, kind string) ([]byte, error) {
	stat, e := os.Stat(name)
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > 1<<20 {
		return nil, errors.New("Не удалось прочитать PEM-файл размером до 1 MiB.")
	}
	raw, e := os.ReadFile(name)
	if e != nil {
		return nil, errors.New("Не удалось прочитать PEM-файл.")
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != kind {
		return nil, errors.New("Неверный формат PEM-файла.")
	}
	return block.Bytes, nil
}
func Sign(caFile, caKeyFile, csrFile, out string, days int) error {
	if days < 1 || days > 365 {
		return errors.New("Срок сертификата: 1–365 дней.")
	}
	caDER, e := readPEM(caFile, "CERTIFICATE")
	if e != nil {
		return e
	}
	ca, e := x509.ParseCertificate(caDER)
	if e != nil || !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 || time.Now().Before(ca.NotBefore) || time.Now().After(ca.NotAfter) {
		return errors.New("CA должен быть действующим центром сертификации.")
	}
	keyInfo, e := os.Stat(caKeyFile)
	if e != nil || keyInfo.Mode().Perm()&0077 != 0 {
		return errors.New("CA private key требует права 0600 или 0400.")
	}
	raw, e := os.ReadFile(caKeyFile)
	if e != nil || len(raw) > 1<<20 {
		return errors.New("Не удалось прочитать CA private key.")
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	pair, e := tls.X509KeyPair(caPEM, raw)
	if e != nil {
		return errors.New("CA certificate/private key не соответствуют друг другу.")
	}
	signer, ok := pair.PrivateKey.(crypto.Signer)
	if !ok {
		return errors.New("Неподдерживаемый ключ CA.")
	}
	csrDER, e := readPEM(csrFile, "CERTIFICATE REQUEST")
	if e != nil {
		return e
	}
	csr, e := x509.ParseCertificateRequest(csrDER)
	if e != nil || csr.CheckSignature() != nil || strings.TrimSpace(csr.Subject.CommonName) == "" {
		return errors.New("Неверный CSR или его подпись.")
	}
	now := time.Now().UTC()
	end := now.Add(time.Duration(days) * 24 * time.Hour)
	if end.After(ca.NotAfter) {
		return errors.New("Срок клиентского сертификата превышает срок CA.")
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return e
	}
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: csr.Subject.CommonName}, NotBefore: now.Add(-time.Minute), NotAfter: end, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, e := x509.CreateCertificate(rand.Reader, leaf, ca, csr.PublicKey, signer)
	if e != nil {
		return errors.New("Не удалось подписать клиентский сертификат.")
	}
	chain := append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), caPEM...)
	return writeNew(out, chain, 0644)
}
func Inspect(name string) (string, error) {
	der, e := readPEM(name, "CERTIFICATE")
	if e != nil {
		return "", e
	}
	c, e := x509.ParseCertificate(der)
	if e != nil {
		return "", errors.New("Некорректный сертификат.")
	}
	return fmt.Sprintf("Subject: %s\nIssuer: %s\nSerial: %s\nValidity: %s — %s\nSHA-256: %x\n", c.Subject, c.Issuer, c.SerialNumber, c.NotBefore.UTC().Format(time.RFC3339), c.NotAfter.UTC().Format(time.RFC3339), sha256.Sum256(c.Raw)), nil
}
