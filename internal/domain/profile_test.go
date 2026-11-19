package domain

import "testing"

func TestProfileNormalizesAddressesAndValidatesInputs(t *testing.T) {
	valid := ConnectionProfile{Name: "Учебная клиника", HTTPSURL: "https://LOCALHOST:5201/", MLLPHost: "localhost", MLLPPort: 2575, HTTPSCAFile: "ca.pem", MLLPCAFile: "ca.pem", ClientCertFile: "client.pem", ClientKeyFile: "client.key", SourceTimeZone: "Europe/Moscow"}
	normalized, err := valid.Normalize()
	if err != nil || normalized.HTTPSURL != "https://localhost:5201" {
		t.Fatal("valid profile rejected")
	}
	for _, change := range []func(*ConnectionProfile){
		func(p *ConnectionProfile) { p.HTTPSURL = "http://localhost:5201" },
		func(p *ConnectionProfile) { p.HTTPSURL = "https://user:secret@localhost" },
		func(p *ConnectionProfile) { p.HTTPSURL = "https://localhost/api?token=secret" },
		func(p *ConnectionProfile) { p.MLLPHost = "https://localhost" },
		func(p *ConnectionProfile) { p.MLLPPort = 0 },
		func(p *ConnectionProfile) { p.MLLPPort = 65536 },
		func(p *ConnectionProfile) { p.SourceTimeZone = "Unknown/Zone" },
		func(p *ConnectionProfile) { p.ClientKeyFile = "" },
	} {
		p := valid
		change(&p)
		if _, err := p.Normalize(); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
}
