package ports

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestPayloadIsPrivateAndOwnsItsBytes(t *testing.T) {
	raw := []byte("UAC|synthetic-private-payload\r")
	payload := NewPayload(raw)
	raw[0] = 'X'
	copy := payload.Bytes()
	if string(copy) != "UAC|synthetic-private-payload\r" {
		t.Fatal("input changed stored payload")
	}
	copy[0] = 'Y'
	if payload.Bytes()[0] != 'U' {
		t.Fatal("caller changed payload through accessor")
	}
	message := Message{ControlID: "safe-id", Kind: PatientMessage, Body: payload}
	for _, format := range []string{"%s", "%v", "%+v", "%#v", "%q"} {
		if strings.Contains(fmt.Sprintf(format, message), "synthetic-private-payload") {
			t.Fatal("raw UAC appeared in diagnostics")
		}
	}
	encoded, err := json.Marshal(message)
	if err != nil || strings.Contains(string(encoded), "synthetic-private-payload") {
		t.Fatal("raw UAC appeared in JSON")
	}
}
