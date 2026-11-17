package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCredentialsStayPrivateInDiagnostics(t *testing.T) {
	const raw = "synthetic-private-credential"
	credential := NewCredential(raw)
	if credential.Value() != raw || credential.Empty() || !NewCredential("").Empty() {
		t.Fatal("transport cannot retrieve its credential")
	}
	for _, format := range []string{"%s", "%v", "%+v", "%#v", "%q"} {
		for _, value := range []any{credential, &credential, Session{AccessToken: credential, RefreshToken: credential}} {
			if strings.Contains(fmt.Sprintf(format, value), raw) {
				t.Fatal("credential appeared in diagnostic formatting")
			}
		}
	}
	rawJSON, err := json.Marshal(Session{AccessToken: credential, RefreshToken: credential})
	if err != nil || strings.Contains(string(rawJSON), raw) {
		t.Fatal("credential appeared in JSON")
	}
}
