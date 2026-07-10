package resizehandler

import "testing"

func TestParseOriginalKey(t *testing.T) {
	t.Parallel()

	owner, imageID, err := parseOriginalKey("originals/018f47f2-6ad4-7d8a-a88e-7e00d8f94311/018f47f2-8324-7ad7-a95b-fdf549f14a70")
	if err != nil {
		t.Fatalf("parseOriginalKey() error = %v", err)
	}
	if owner != "018f47f2-6ad4-7d8a-a88e-7e00d8f94311" {
		t.Fatalf("owner = %q", owner)
	}
	if imageID != "018f47f2-8324-7ad7-a95b-fdf549f14a70" {
		t.Fatalf("imageID = %q", imageID)
	}

	invalid := []string{
		"originals/not-a-uuid/018f47f2-8324-7ad7-a95b-fdf549f14a70",
		"jobs/018f47f2-6ad4-7d8a-a88e-7e00d8f94311/018f47f2-8324-7ad7-a95b-fdf549f14a70",
		"originals/018f47f2-6ad4-7d8a-a88e-7e00d8f94311/../../another-key",
	}
	for _, key := range invalid {
		if _, _, err := parseOriginalKey(key); err == nil {
			t.Errorf("parseOriginalKey(%q) unexpectedly succeeded", key)
		}
	}
}
