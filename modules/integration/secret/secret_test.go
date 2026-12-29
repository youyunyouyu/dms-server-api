package secret

import "testing"

func TestSealOpenRoundTrip(t *testing.T) {
	const master = "test-master-key"
	cipher, err := Seal(master, "app-secret-value")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if cipher == "app-secret-value" {
		t.Fatal("cipher text must not equal plaintext")
	}
	plain, err := Open(master, cipher)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if plain != "app-secret-value" {
		t.Fatalf("want app-secret-value, got %q", plain)
	}
}

func TestOpenRejectsWrongKeyAndTamper(t *testing.T) {
	cipher, err := Seal("key-a", "v")
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := Open("key-b", cipher); err == nil {
		t.Fatal("wrong key must fail")
	}
	// 翻转最后一个字符制造篡改
	tampered := cipher[:len(cipher)-2] + "AA"
	if _, err := Open("key-a", tampered); err == nil {
		t.Fatal("tampered cipher must fail")
	}
	if _, err := Open("key-a", "not-base64!!"); err == nil {
		t.Fatal("invalid base64 must fail")
	}
}
