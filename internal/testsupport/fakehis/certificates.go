package fakehis

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"time"
)

type certificates struct {
	roots          *x509.CertPool
	caPEM          []byte
	server, client tls.Certificate
}

func createCertificates(config Config) (certificates, error) {
	var result certificates
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return result, err
	}
	now := time.Now().UTC()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "HL7 ephemeral test CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		return result, err
	}
	result.caPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	// Parse to retain the actual certificate's subject/public key in the pool.
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return result, err
	}
	result.roots = x509.NewCertPool()
	result.roots.AddCert(parsed)
	authority := certificateAuthority{cert: parsed, key: key, der: der}
	result.server, err = authority.issue(config, "localhost", false)
	if err != nil {
		return result, err
	}
	cn := config.ClientCommonName
	if cn == "" {
		cn = "Synthetic HL7 Import"
	}
	result.client, err = authority.issue(config, cn, true)
	return result, err
}

type certificateAuthority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	der  []byte
}

func (authority certificateAuthority) issue(config Config, commonName string, client bool) (tls.Certificate, error) {
	now := time.Now().UTC()
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: commonName}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	if client {
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		if config.ClientExpired {
			leaf.NotBefore = now.Add(-2 * time.Hour)
			leaf.NotAfter = now.Add(-time.Hour)
		}
		if config.ClientWrongEKU {
			leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}
	} else {
		leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		leaf.DNSNames = []string{"localhost"}
		leaf.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	encoded, err := x509.CreateCertificate(rand.Reader, leaf, authority.cert, &leafKey.PublicKey, authority.key)
	if err != nil {
		return tls.Certificate{}, err
	}
	decoded, err := x509.ParseCertificate(encoded)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{encoded, authority.der}, PrivateKey: leafKey, Leaf: decoded}, nil
}
