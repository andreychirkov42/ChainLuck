package secrets

import "testing"

func TestHashMatchesKnownKeccak256Value(t *testing.T) {
	secret := Secret{}
	want := "0x290decd9548b62a8d60345a988386fc84ba6bc95484008f6362f93160ef3e563"

	got := secret.Hash()

	if got.Hex() != want {
		t.Fatalf("Hash() = %s, want %s", got.Hex(), want)
	}
}

func TestGenerateCreatesDifferentSecrets(t *testing.T) {
	first := Generate()
	second := Generate()

	if first == (Secret{}) || second == (Secret{}) {
		t.Fatal("Generate() returned an empty secret")
	}
	if first == second {
		t.Fatal("Generate() returned identical secrets")
	}
}
