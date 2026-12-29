package runtimeinfo

import "testing"

func TestClassify(t *testing.T) {
	tests := []struct {
		name      string
		goos      string
		prootHint bool
		want      string
	}{
		{name: "native android", goos: "android", want: "android-native"},
		{name: "linux with proot hint", goos: "linux", prootHint: true, want: "linux-proot-suspected"},
		{name: "linux without hint remains unknown", goos: "linux", want: "linux-runtime-unknown"},
		{name: "other platform", goos: "windows", want: "other"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := classify(test.goos, test.prootHint); got != test.want {
				t.Fatalf("classify()=%q, want %q", got, test.want)
			}
		})
	}
}
