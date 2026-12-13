package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseJSONDuration(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr string
		want    int
	}{
		{name: "seconds", value: "20s", want: 20},
		{name: "compound", value: "1m1s", want: 61},
		{name: "zero", value: "0s", want: 0},
		{name: "negative", value: "-1s", want: -1},
		{name: "invalid", value: "invalid", wantErr: "parse duration"},
		{name: "empty", value: "", wantErr: "parse duration"},
		{name: "fractional milliseconds", value: "1500ms", wantErr: "whole number of seconds"},
		{name: "fractional seconds", value: "1.5s", wantErr: "whole number of seconds"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseJSONDuration(test.value)
			if test.wantErr != "" {
				require.ErrorContains(t, err, test.wantErr)
				return
			}

			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}
