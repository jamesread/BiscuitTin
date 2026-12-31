package app

import "testing"

func TestChoosePads(t *testing.T) {
	cases := []struct {
		name  string
		names [maxGamepads]string
		want  [maxGamepads]bool
	}{
		{
			name:  "steam virtual pad beside the real controller is ignored",
			names: [maxGamepads]string{"Xbox Wireless Controller", "Microsoft X-Box 360 pad 0"},
			want:  [maxGamepads]bool{true, false},
		},
		{
			name:  "steam virtual pad alone is kept",
			names: [maxGamepads]string{"", "Microsoft X-Box 360 pad 0"},
			want:  [maxGamepads]bool{false, true},
		},
		{
			name:  "a real 360 pad is not mistaken for a virtual one",
			names: [maxGamepads]string{"Microsoft X-Box 360 pad", "Microsoft X-Box 360 pad 1"},
			want:  [maxGamepads]bool{true, false},
		},
		{
			name:  "two physical pads are both kept",
			names: [maxGamepads]string{"Xbox Wireless Controller", "", "8BitDo Pro 2"},
			want:  [maxGamepads]bool{true, false, true},
		},
	}
	for _, c := range cases {
		if got := choosePads(c.names); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
