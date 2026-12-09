package coverpdf

import (
	"context"
	"os"
	"testing"
)

func TestPageCountAndPrepend(t *testing.T) {
	ctx := context.Background()
	scan := BlankPDF(5)
	if n, err := PageCount(ctx, scan); err != nil || n != 5 {
		t.Fatalf("PageCount = %d, %v", n, err)
	}
	cover, err := Page("CSE4103-26-0001")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := PageCount(ctx, cover); err != nil || n != 1 {
		t.Fatalf("cover pages = %d, %v", n, err)
	}
	out, err := Prepend(ctx, "CSE4103-26-0001", scan)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := PageCount(ctx, out); err != nil || n != 6 {
		t.Fatalf("merged pages = %d, %v", n, err)
	}
	if p := os.Getenv("COVER_OUT"); p != "" {
		_ = os.WriteFile(p, out, 0o644)
	}
}

func TestPageCountRejectsGarbage(t *testing.T) {
	if _, err := PageCount(context.Background(), []byte("%PDF-1.4\nnot really")); err == nil {
		t.Fatal("expected an error")
	}
}
