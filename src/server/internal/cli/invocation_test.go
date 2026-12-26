package cli

import (
	"reflect"
	"testing"
)

func TestIsCLIInvocation(t *testing.T) {
	if IsCLIInvocation(nil) {
		t.Fatal("empty args must start server")
	}
	for _, args := range [][]string{
		{"-host", "0.0.0.0"},
		{"-http-port", "18081"},
		{"-cli", "on"},
		{"-cli-remote"},
	} {
		if IsCLIInvocation(args) {
			t.Errorf("IsCLIInvocation(%v)=true, want false", args)
		}
	}
	for _, args := range [][]string{
		{"status"},
		{"--endpoint", "http://127.0.0.1:18181", "status"},
		{"-e", "http://127.0.0.1:18181", "status"},
		{"--pretty", "status"},
		{"--token", "abc", "status"},
		{"--timeout-ms", "5000", "doctor"},
		{"--insecure", "--endpoint", "https://127.0.0.1:18443", "status"},
		{"--ca", "/tmp/ca.pem", "status"},
	} {
		if !IsCLIInvocation(args) {
			t.Errorf("IsCLIInvocation(%v)=false, want true", args)
		}
	}
}

func TestNormalizeArgs(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"status", "--endpoint", "http://x"}, []string{"status", "--endpoint", "http://x"}},
		{[]string{"--endpoint", "http://x", "status"}, []string{"status", "--endpoint", "http://x"}},
		{[]string{"-e", "http://x", "--pretty", "status"}, []string{"status", "-e", "http://x", "--pretty"}},
		{[]string{"--token=abc", "doctor"}, []string{"doctor", "--token=abc"}},
		{[]string{"--insecure", "status"}, []string{"status", "--insecure"}},
		{[]string{"--endpoint", "http://x"}, []string{"--endpoint", "http://x"}},
		{[]string{"-host", "0.0.0.0"}, []string{"-host", "0.0.0.0"}},
	}
	for _, tc := range cases {
		if got := NormalizeArgs(tc.args); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("NormalizeArgs(%v)=%v, want %v", tc.args, got, tc.want)
		}
	}
}
