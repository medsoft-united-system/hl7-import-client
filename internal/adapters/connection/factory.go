package connection

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/ports"
)

type Factory struct{}

func NewFactory() *Factory                          { return &Factory{} }
func failure(code domain.ConnectionErrorCode) error { return domain.ConnectionError{Code: code} }

func (f *Factory) Prepare(ctx context.Context, p domain.ConnectionProfile) (ports.PreparedConnection, error) {
	var result ports.PreparedConnection
	if err := ctx.Err(); err != nil {
		return result, classify(err)
	}
	p, err := p.Normalize()
	if err != nil {
		return result, err
	}
	paths := []*string{&p.HTTPSCAFile, &p.MLLPCAFile, &p.ClientCertFile, &p.ClientKeyFile}
	for _, name := range paths {
		absolute, err := filepath.Abs(*name)
		if err != nil {
			return result, failure(domain.InvalidCertificate)
		}
		*name = absolute
	}
	httpsCA, err := readMaterial(p.HTTPSCAFile, false)
	if err != nil {
		return result, err
	}
	mllpCA, err := readMaterial(p.MLLPCAFile, false)
	if err != nil {
		return result, err
	}
	certPEM, err := readMaterial(p.ClientCertFile, false)
	if err != nil {
		return result, err
	}
	keyPEM, err := readMaterial(p.ClientKeyFile, true)
	if err != nil {
		return result, err
	}
	httpsRoots, err := caPool(httpsCA)
	if err != nil {
		return result, err
	}
	mllpRoots, err := caPool(mllpCA)
	if err != nil {
		return result, err
	}
	clientCert, err := clientIdentity(certPEM, keyPEM)
	if err != nil {
		return result, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: httpsRoots}
	transport.TLSHandshakeTimeout = 10 * time.Second
	auth := &authClient{origin: p.HTTPSURL, http: &http.Client{Transport: transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	probe := &mllpProbe{address: net.JoinHostPort(p.MLLPHost, strconv.Itoa(p.MLLPPort)), tls: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: mllpRoots, ServerName: p.MLLPHost, Certificates: []tls.Certificate{clientCert}}}
	bound := p
	bound.CredentialRef = ""
	bound.Name = ""
	bound.SourceTimeZone = ""
	encoded, _ := json.Marshal(bound)
	hash := sha256.New()
	for _, part := range [][]byte{encoded, httpsCA, mllpCA, certPEM} {
		hash.Write(part)
		hash.Write([]byte{0})
	}
	return ports.PreparedConnection{Profile: p, Binding: hex.EncodeToString(hash.Sum(nil)), Auth: auth, MLLP: probe, Transport: probe}, nil
}

func readMaterial(name string, private bool) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, failure(domain.InvalidCertificate)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, failure(domain.InvalidCertificate)
	}
	if private && info.Mode().Perm()&0077 != 0 {
		return nil, failure(domain.PrivateKeyPermissions)
	}
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, failure(domain.InvalidCertificate)
	}
	return raw, nil
}

func caPool(raw []byte) (*x509.CertPool, error) {
	pool := x509.NewCertPool()
	count := 0
	for len(bytes.TrimSpace(raw)) > 0 {
		block, rest := pem.Decode(raw)
		if block == nil {
			return nil, failure(domain.InvalidCertificate)
		}
		if block.Type != "CERTIFICATE" {
			return nil, failure(domain.InvalidCertificate)
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !cert.IsCA || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
			return nil, failure(domain.InvalidCertificate)
		}
		pool.AddCert(cert)
		count++
		raw = rest
	}
	if count == 0 {
		return nil, failure(domain.InvalidCertificate)
	}
	return pool, nil
}

func clientIdentity(certPEM, keyPEM []byte) (tls.Certificate, error) {
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return cert, failure(domain.InvalidCertificate)
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return cert, failure(domain.InvalidCertificate)
	}
	validEKU := false
	for _, eku := range leaf.ExtKeyUsage {
		if eku == x509.ExtKeyUsageClientAuth {
			validEKU = true
		}
	}
	if leaf.IsCA || !validEKU || time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
		return cert, failure(domain.InvalidCertificate)
	}
	cert.Leaf = leaf
	return cert, nil
}

func certificateInfo(state tls.ConnectionState) ports.CertificateInfo {
	if len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 {
		return ports.CertificateInfo{}
	}
	cert := state.PeerCertificates[0]
	sum := sha256.Sum256(cert.Raw)
	info := ports.CertificateInfo{Subject: cert.Subject.String(), Issuer: cert.Issuer.String(), SerialNumber: cert.SerialNumber.String(), SHA256Fingerprint: hex.EncodeToString(sum[:]), DNSNames: append([]string(nil), cert.DNSNames...), NotBefore: cert.NotBefore.UTC(), NotAfter: cert.NotAfter.UTC()}
	for _, ip := range cert.IPAddresses {
		info.IPAddresses = append(info.IPAddresses, ip.String())
	}
	return info
}
