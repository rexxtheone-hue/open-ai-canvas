package app

import (
	"reflect"
	"testing"

	"yingce/backend/internal/model"
)

func TestAudioChannelRouteRules(t *testing.T) {
	svc, _ := newStudioTestService(t)
	item := &model.ChannelModel{ID: "entry", Capability: "audio"}
	rules, err := svc.normalizeChannelModelRouteRules(item, []model.ChannelModelRouteRule{{Targets: []string{"entry"}}})
	if err != nil || len(rules) != 1 || !reflect.DeepEqual(rules[0].Resolutions, []string{channelRouteAnyResolution}) || !reflect.DeepEqual(rules[0].Targets, []string{channelRouteSelf}) {
		t.Fatalf("rules=%+v err=%v", rules, err)
	}
	item.RouteRules = []model.ChannelModelRouteRule{{Resolutions: []string{channelRouteAnyResolution}, Targets: []string{channelRouteSelf, "backup"}}}
	if got := channelRouteTargetsForConfig(item, map[string]any{}, false); !reflect.DeepEqual(got, []string{"entry", "backup"}) {
		t.Fatalf("targets=%v", got)
	}
	if _, err := svc.normalizeChannelModelRouteRules(item, []model.ChannelModelRouteRule{{MinSeconds: 5, Targets: []string{"entry"}}}); err == nil {
		t.Fatal("音频规则不该接受时长区间")
	}
}
