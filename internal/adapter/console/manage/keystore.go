package manage

import (
	"crypto/tls"
	"fmt"
	"os"

	"software.sslmate.com/src/go-pkcs12"
)

// Keystore reads the certificate of a PKCS12 file, as keytool and openssl make them.
func Keystore(file, password string) (*tls.Config, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	key, certificate, others, err := pkcs12.DecodeChain(data, password)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	chain := tls.Certificate{PrivateKey: key, Leaf: certificate, Certificate: [][]byte{certificate.Raw}}
	for _, c := range others {
		chain.Certificate = append(chain.Certificate, c.Raw)
	}
	return &tls.Config{Certificates: []tls.Certificate{chain}, MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}}, nil
}
