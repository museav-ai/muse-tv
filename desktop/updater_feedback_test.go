package main

import "testing"

func TestDesktopReleaseVersion(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want int
	}{
		{"app-v1.9.1", 0}, {"app-v1.10.0", -1}, {"app-v1.8.9", 1},
	} {
		version, err := releaseVersion(tc.tag)
		if err != nil || compareSemver("1.9.1", version) != tc.want {
			t.Errorf("%s: %s, %v", tc.tag, version, err)
		}
	}
	for _, tag := range []string{"v2.0.0", "app-v", "app-v1.2.3-rc1"} {
		if _, err := releaseVersion(tag); err == nil {
			t.Errorf("accepted %s", tag)
		}
	}
	if _, err := releaseVersion("app-v" + museTVVersion); err != nil {
		t.Fatal(err)
	}
}
