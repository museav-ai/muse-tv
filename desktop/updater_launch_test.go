package main

import (
	"reflect"
	"testing"
)

func TestUpdaterLaunchArgs(t *testing.T) {
	t.Setenv("REEL_STUDIO_DATA_DIR", "/tmp/muse-tv-isolated")
	if got, want := updaterLaunchArgs("/Applications/muse-tv.app", false, ""), []string{"open", "-n", "/Applications/muse-tv.app"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("normal launch args = %#v, want %#v", got, want)
	}
	got := updaterLaunchArgs("/Applications/muse-tv.app", true, "/tmp/muse-tv-isolated")
	want := []string{"open", "-n", "--env", "REEL_STUDIO_TEST_MODE=1", "--env", "REEL_STUDIO_DATA_DIR=/tmp/muse-tv-isolated", "/Applications/muse-tv.app"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("test launch args = %#v, want %#v", got, want)
	}
}
