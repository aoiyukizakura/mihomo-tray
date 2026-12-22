package loopback

import "testing"

func TestNormalizeAndExposureTable(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantAddr  string
		wantClass Exposure
	}{
		{"default empty", "", "127.0.0.1:9090", ExposureLoopback},
		{"default whitespace", " \t ", "127.0.0.1:9090", ExposureLoopback},
		{"ipv4 loopback", "127.0.0.1:9091", "127.0.0.1:9091", ExposureLoopback},
		{"other ipv4 loopback", "127.0.0.2:9092", "127.0.0.2:9092", ExposureLoopback},
		{"localhost", "localhost:9093", "127.0.0.1:9093", ExposureLoopback},
		{"localhost case", "LoCaLhOsT:9094", "127.0.0.1:9094", ExposureLoopback},
		{"localhost trailing dot", "localhost.:9095", "127.0.0.1:9095", ExposureLoopback},
		{"localhost default port", "localhost", "127.0.0.1:9090", ExposureLoopback},
		{"ipv6 loopback with port", "[::1]:9096", "[::1]:9096", ExposureLoopback},
		{"ipv6 loopback no port", "[::1]", "[::1]:9090", ExposureLoopback},
		{"bare ipv6 loopback", "::1", "[::1]:9090", ExposureLoopback},
		{"http prefix", " http://127.0.0.1:9097 ", "127.0.0.1:9097", ExposureLoopback},
		{"https prefix strips to local", "HTTPS://localhost:9098", "127.0.0.1:9098", ExposureLoopback},
		{"ipv4 wildcard", "0.0.0.0:9099", "127.0.0.1:9099", ExposureWildcard},
		{"empty host", ":9100", "127.0.0.1:9100", ExposureWildcard},
		{"bare port", "9101", "127.0.0.1:9101", ExposureWildcard},
		{"bare ipv6 wildcard", "::", "127.0.0.1:9090", ExposureWildcard},
		{"bracketed ipv6 wildcard", "[::]", "127.0.0.1:9090", ExposureWildcard},
		{"bare ipv4 wildcard", "0.0.0.0", "127.0.0.1:9090", ExposureWildcard},
		{"remote ipv4", "192.168.1.10:9102", "127.0.0.1:9102", ExposureRemote},
		{"remote ipv4 default port", "192.168.1.10", "127.0.0.1:9090", ExposureRemote},
		{"dns hostname", "controller.example:9443", "127.0.0.1:9443", ExposureUncertain},
		{"https remote host", "https://controller.example:9443", "127.0.0.1:9443", ExposureUncertain},
		{"unbracketed ipv6 with port", "2001:db8::1:9443", "127.0.0.1:9090", ExposureRemote},
		{"invalid port zero", "localhost:0", "127.0.0.1:9090", ExposureUncertain},
		{"invalid port high", "localhost:65536", "127.0.0.1:9090", ExposureUncertain},
		{"invalid port text", "localhost:http", "127.0.0.1:9090", ExposureUncertain},
		{"other scheme", "ftp://localhost:9103", "127.0.0.1:9090", ExposureUncertain},
		{"userinfo", "user@localhost:9104", "127.0.0.1:9090", ExposureUncertain},
		{"path suffix", "localhost:9105/configs", "127.0.0.1:9090", ExposureUncertain},
		{"malformed bracket", "[::1", "127.0.0.1:9090", ExposureUncertain},
		{"whitespace inside", "localhost: 9106", "127.0.0.1:9090", ExposureUncertain},
		{"empty numeric", "0", "127.0.0.1:9090", ExposureUncertain},
		{"negative numeric", "-1", "127.0.0.1:9090", ExposureUncertain},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr, class := Normalize(tc.raw)
			if addr != tc.wantAddr || class != tc.wantClass {
				t.Fatalf("Normalize(%q) = (%q, %q), want (%q, %q)", tc.raw, addr, class, tc.wantAddr, tc.wantClass)
			}
		})
	}
}

func TestIsLoopbackHost(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST", "127.0.0.1", "127.0.0.2", "::1"} {
		if !IsLoopbackHost(host) {
			t.Errorf("IsLoopbackHost(%q) = false", host)
		}
	}
	for _, host := range []string{"", "localhost.", "localhost.example", "127.0.0.1.example", "192.168.1.1", "::", "2001:db8::1"} {
		if IsLoopbackHost(host) {
			t.Errorf("IsLoopbackHost(%q) = true", host)
		}
	}
}
