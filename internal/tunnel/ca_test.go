package tunnel

import (
	"crypto/tls"
	"crypto/x509"
	"testing"
	"time"
)

func TestCARoundtrip(t *testing.T) {
	dir := t.TempDir()
	ca, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	ca2, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if Fingerprint(ca.cert.Raw) != Fingerprint(ca2.cert.Raw) {
		t.Fatal("CA not stable across reload")
	}

	issued, err := ca.SignAgent("agt_test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(issued.Fingerprint) != 64 {
		t.Fatalf("bad fingerprint %q", issued.Fingerprint)
	}
	pair, err := tls.X509KeyPair(issued.CertPEM, issued.KeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatalf("client chain: %v", err)
	}
	if leaf.Subject.CommonName != "agt_test" {
		t.Fatalf("CN binds agent: %q", leaf.Subject.CommonName)
	}

	srv, err := ca.SignServer(time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	srvLeaf, err := x509.ParseCertificate(srv.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srvLeaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "localhost"}); err != nil {
		t.Fatalf("server chain: %v", err)
	}
}
