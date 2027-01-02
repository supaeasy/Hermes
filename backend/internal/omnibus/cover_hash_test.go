package omnibus

import "testing"

func TestCoverHashMatchesImageHashShapeAndDistance(t *testing.T) {
	distance, err := CoverHashDistance("0000000000000000", "0000000000000001")
	if err != nil || distance != 1 {
		t.Fatalf("unexpected ImageHash hamming distance: %d %v", distance, err)
	}
	if _, err := NormalizeCoverHash("native-dhash"); err == nil {
		t.Fatal("accepted a non-ImageHash descriptor")
	}
}
