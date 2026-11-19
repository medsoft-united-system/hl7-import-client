package domain

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

type ConnectionProfile struct {
	Name           string `json:"name"`
	HTTPSURL       string `json:"httpsUrl"`
	MLLPHost       string `json:"mllpHost"`
	MLLPPort       int    `json:"mllpPort"`
	HTTPSCAFile    string `json:"httpsCaFile"`
	MLLPCAFile     string `json:"mllpCaFile"`
	ClientCertFile string `json:"clientCertFile"`
	ClientKeyFile  string `json:"clientKeyFile"`
	SourceTimeZone string `json:"sourceTimeZone"`
	CredentialRef  string `json:"credentialRef,omitempty"`
}

func (p ConnectionProfile) Normalize() (ConnectionProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 128 {
		return p, ConnectionError{Code: InvalidProfile, Field: "Название профиля"}
	}
	u, err := url.Parse(strings.TrimSpace(p.HTTPSURL))
	if err != nil {
		return p, ConnectionError{Code: InvalidProfile, Field: "HTTPS URL"}
	}
	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/") {
		return p, ConnectionError{Code: InvalidProfile, Field: "HTTPS URL"}
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return p, ConnectionError{Code: InvalidProfile, Field: "HTTPS порт"}
		}
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = ""
	p.HTTPSURL = u.String()
	p.MLLPHost = strings.ToLower(strings.TrimSpace(p.MLLPHost))
	if !validHost(p.MLLPHost) || p.MLLPPort < 1 || p.MLLPPort > 65535 {
		return p, ConnectionError{Code: InvalidProfile, Field: "MLLP host/port"}
	}
	for _, field := range []struct{ name, value string }{{"CA HTTPS", p.HTTPSCAFile}, {"CA MLLP", p.MLLPCAFile}, {"Client certificate", p.ClientCertFile}, {"Private key", p.ClientKeyFile}} {
		if strings.TrimSpace(field.value) == "" {
			return p, ConnectionError{Code: InvalidProfile, Field: field.name}
		}
	}
	if _, err := time.LoadLocation(p.SourceTimeZone); err != nil || p.SourceTimeZone == "" {
		return p, ConnectionError{Code: InvalidProfile, Field: "SourceTimeZone"}
	}
	return p, nil
}

func validHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

type StoredCredential struct {
	Binding string
	Key     Credential
}
