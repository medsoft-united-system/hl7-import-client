package certificates

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCSRSigningAndNoOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "name with spaces")
	paths, e := CreateCSR(dir, "service account")
	if e != nil {
		t.Fatal(e)
	}
	before, _ := os.ReadFile(paths.Key)
	if _, e = CreateCSR(dir, "other"); e == nil {
		t.Fatal("key overwritten")
	}
	after, _ := os.ReadFile(paths.Key)
	if string(before) != string(after) {
		t.Fatal("old key changed")
	}
	stat, _ := os.Stat(paths.Key)
	if stat.Mode().Perm() != 0600 {
		t.Fatal("key permissions")
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	now := time.Now()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "temporary offline CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(48 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, e := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	keyder, _ := x509.MarshalPKCS8PrivateKey(key)
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	keyFile := filepath.Join(t.TempDir(), "ca.key")
	os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600)
	os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyder}), 0600)
	out := filepath.Join(dir, "client.pem")
	if e = Sign(caFile, keyFile, paths.CSR, out, 1); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(out)
	block, _ := pem.Decode(raw)
	leaf, e := x509.ParseCertificate(block.Bytes)
	if e != nil {
		t.Fatal(e)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	if _, e = leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); e != nil {
		t.Fatal(e)
	}
	if leaf.Subject.CommonName != "service account" || leaf.IsCA {
		t.Fatal("wrong certificate")
	}
	if e = Sign(caFile, keyFile, paths.CSR, out, 1); e == nil {
		t.Fatal("cert overwritten")
	}
}
