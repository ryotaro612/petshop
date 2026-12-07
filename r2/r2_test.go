package r2_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/r2"
)

func TestConfigHidesTheTokenWhenPrinted(t *testing.T) {
	t.Parallel()
	sut := r2.Config{Bucket: "petshop", AccountID: "account", KeyID: "key-id", Secret: "secret"}

	got := fmt.Sprintf("%v %+v", sut, struct{ R2 r2.Config }{sut})

	if strings.Contains(got, "key-id") || strings.Contains(got, "secret") || !strings.Contains(got, "petshop") {
		t.Errorf("printed Config = %q, want the bucket without the token", got)
	}
}
