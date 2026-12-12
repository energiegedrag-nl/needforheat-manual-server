package parser

import "testing"

// Manuals from a firmware repository go under the device type folder name, not the repository name.
func TestDeviceRepoDestinationUsesDeviceName(t *testing.T) {
	repo := DeviceRepoSource{deviceName: "nfh-co2-occupancy-scd41-m5coreink-firmware"}
	got := repo.GetDestinationFilePath("docs/manuals/installation/languages/nl-NL.md")
	want := "devices/nfh-co2-occupancy-scd41-m5coreink-firmware/installation/manufacturer/languages/nl-NL.md"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// charts.json in docs/manuals goes to the manufacturer folder of the device type.
func TestDeviceRepoChartsDestination(t *testing.T) {
	repo := DeviceRepoSource{deviceName: "nfh-p1-reader-firmware"}
	got := repo.GetDestinationFilePath("docs/manuals/charts.json")
	want := "devices/nfh-p1-reader-firmware/manufacturer/charts.json"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
