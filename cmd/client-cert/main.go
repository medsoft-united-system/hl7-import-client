package main

import (
	"flag"
	"fmt"
	"github.com/medsoft-united-system/hl7-import-client/internal/certificates"
	"os"
)

func main() {
	mode := flag.String("mode", "csr", "csr, sign or inspect")
	cn := flag.String("cn", "", "Имя сервисного аккаунта (CN)")
	out := flag.String("out", ".secrets/client", "Каталог CSR или путь сертификата для sign")
	ca := flag.String("ca-cert", "", "CA certificate PEM")
	key := flag.String("ca-key", "", "CA private key PEM (offline only)")
	csr := flag.String("csr", "", "CSR PEM")
	cert := flag.String("cert", "", "Certificate PEM to inspect")
	days := flag.Int("days", 30, "Validity days")
	flag.Parse()
	var err error
	switch *mode {
	case "csr":
		var p certificates.Paths
		p, err = certificates.CreateCSR(*out, *cn)
		if err == nil {
			fmt.Printf("Созданы private key (0600) и CSR:\n%s\n%s\n", p.Key, p.CSR)
		}
	case "sign":
		err = certificates.Sign(*ca, *key, *csr, *out, *days)
		if err == nil {
			fmt.Println("Клиентский сертификат подписан. API key выдаётся отдельно в HIS.")
		}
	case "inspect":
		var text string
		text, err = certificates.Inspect(*cert)
		if err == nil {
			fmt.Print(text)
		}
	default:
		err = fmt.Errorf("Укажите mode: csr, sign или inspect.")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
