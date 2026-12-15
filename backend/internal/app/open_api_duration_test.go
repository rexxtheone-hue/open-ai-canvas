package app

import "testing"

func TestWorkflowClipsShorterThanTheModelMinimumAreRaised(t *testing.T) {
	seedance := &OpenAPIModel{MinDuration: 5, MaxDuration: 30, DefaultDuration: 5}
	for _, c := range []struct {
		req  OpenAPIGenerationRequest
		want int
	}{
		{OpenAPIGenerationRequest{Duration: 4, RaiseShortDuration: true}, 5},
		{OpenAPIGenerationRequest{Duration: 7, RaiseShortDuration: true}, 7},
		{OpenAPIGenerationRequest{RaiseShortDuration: true}, 5},
		{OpenAPIGenerationRequest{Duration: 4}, 4}, // 用户自己选的时长照旧检查，太短会被拒绝
	} {
		if got := openAPIRequestDuration(seedance, c.req); got != c.want {
			t.Fatalf("%+v: got %d, want %d", c.req, got, c.want)
		}
	}
	fixed := &OpenAPIModel{MinDuration: 5, MaxDuration: 10, Durations: []int{5, 10}}
	if got := openAPIRequestDuration(fixed, OpenAPIGenerationRequest{Duration: 4, RaiseShortDuration: true}); got != 4 {
		t.Fatalf("models with fixed durations are not changed, got %d", got)
	}
}
