package payments

import "testing"

func TestClientMetadataDropsReservedAndEmptyKeys(t *testing.T) {
	t.Parallel()
	got := ClientMetadata(map[string]string{
		"campaign":     "spring",
		"order_id":     "hijack",
		"product_id":   "x",
		"":             "nope",
		"  ref  ":      "A1",
		"order_number": "n",
	})
	if got["campaign"] != "spring" || got["ref"] != "A1" {
		t.Fatalf("got %#v", got)
	}
	if _, ok := got["order_id"]; ok {
		t.Fatal("reserved key kept")
	}
	if ClientMetadata(nil) == nil {
		t.Fatal("nil in must yield empty map")
	}
}

func TestMergeMetadataKeepsExisting(t *testing.T) {
	t.Parallel()
	dst := map[string]string{"order_id": "1", "campaign": "a"}
	got := MergeMetadata(dst, map[string]string{"campaign": "b", "ref": "c"})
	if got["order_id"] != "1" || got["campaign"] != "a" || got["ref"] != "c" {
		t.Fatalf("got %#v", got)
	}
}
