package testsupport

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/medsoft-united-system/hl7-import-client/internal/domain"
	"github.com/medsoft-united-system/hl7-import-client/internal/testsupport/fakehis"
)

// Profile writes only synthetic test material under t.TempDir.
func Profile(t testing.TB, server *fakehis.Server) domain.ConnectionProfile {
	t.Helper()
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.pem")
	cert := filepath.Join(dir, "client.pem")
	key := filepath.Join(dir, "client.key")
	identity := server.ClientTLSConfig().Certificates[0]
	var certPEM []byte
	for _, der := range identity.Certificate {
		certPEM = append(certPEM, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(identity.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{ca: server.CAPEM(), cert: certPEM, key: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})} {
		if err := os.WriteFile(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	host, port, err := net.SplitHostPort(server.MLLPAddress())
	if err != nil {
		t.Fatal(err)
	}
	portNumber, _ := strconv.Atoi(port)
	return domain.ConnectionProfile{Name: "Synthetic clinic", HTTPSURL: server.HTTPSURL(), MLLPHost: host, MLLPPort: portNumber, HTTPSCAFile: ca, MLLPCAFile: ca, ClientCertFile: cert, ClientKeyFile: key, SourceTimeZone: "Europe/Moscow"}
}
