package main

import (
	"strings"
	"testing"
)

func TestContentDispositionFilenameUsesRFC5987Encoding(t *testing.T) {
	header := contentDispositionFilename("gander\u00a0config:=@.json")
	if strings.Contains(header, `\u`) {
		t.Fatalf("header contains Go unicode escape: %s", header)
	}
	if !strings.Contains(header, "filename*=UTF-8''gander%C2%A0config%3A%3D%40.json") {
		t.Fatalf("header missing RFC 5987 filename: %s", header)
	}
}
