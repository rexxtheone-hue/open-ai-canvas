package app

import (
	"reflect"
	"testing"

	"yingce/backend/internal/model"
)

func TestChannelRouteTargetsByDuration(t *testing.T) {
	item := &model.ChannelModel{ID: "short", RouteRules: []model.ChannelModelRouteRule{
		{Resolutions: []string{"720p"}, MaxSeconds: 19, Targets: []string{channelRouteSelf}},
		{Resolutions: []string{"720p"}, MinSeconds: 20, Targets: []string{"long"}},
	}}
	for seconds, want := range map[int][]string{5: {"short"}, 19: {"short"}, 20: {"long"}, 30: {"long"}} {
		if got := channelRouteTargets(item, "720p", seconds, false); !reflect.DeepEqual(got, want) {
			t.Fatalf("%d 秒：got %v want %v", seconds, got, want)
		}
	}
	if got := channelRouteTargets(item, "1080p", 25, false); got != nil {
		t.Fatalf("没有规则的分辨率不该路由：%v", got)
	}
}

func TestChannelRouteRulesRejectOverlappingDurations(t *testing.T) {
	svc, _ := newStudioTestService(t)
	item := &model.ChannelModel{ID: "m", Capability: "video"}
	_, err := svc.normalizeChannelModelRouteRules(item, []model.ChannelModelRouteRule{
		{Resolutions: []string{"720p"}, MaxSeconds: 20, Targets: []string{channelRouteSelf}},
		{Resolutions: []string{"720p"}, MinSeconds: 20, Targets: []string{channelRouteSelf}},
	})
	if err == nil {
		t.Fatal("重叠的时长区间应该被拒绝")
	}
	rules, err := svc.normalizeChannelModelRouteRules(item, []model.ChannelModelRouteRule{
		{Resolutions: []string{"720p"}, MaxSeconds: 19, Targets: []string{channelRouteSelf}},
		{Resolutions: []string{"720p"}, MinSeconds: 20, Targets: []string{channelRouteSelf}},
	})
	if err != nil || len(rules) != 2 {
		t.Fatalf("不重叠的时长区间应该通过：%v %v", rules, err)
	}
}

func TestChannelRouteTargetsPreferReferenceVideoRule(t *testing.T) {
	item := &model.ChannelModel{ID: "entry", RouteRules: []model.ChannelModelRouteRule{
		{Resolutions: []string{"720p"}, MaxSeconds: 19, Targets: []string{"short", "wand"}},
		{Resolutions: []string{"720p"}, MinSeconds: 20, Targets: []string{"long", "wand"}},
		{Resolutions: []string{"720p"}, WithReferenceVideo: true, Targets: []string{"wand"}},
	}}
	if got := channelRouteTargets(item, "720p", 10, true); !reflect.DeepEqual(got, []string{"wand"}) {
		t.Fatalf("带参考视频应直接走 wand：%v", got)
	}
	if got := channelRouteTargets(item, "720p", 10, false); !reflect.DeepEqual(got, []string{"short", "wand"}) {
		t.Fatalf("不带参考视频应走普通规则：%v", got)
	}
	if got := channelRouteTargets(item, "1080p", 10, true); got != nil {
		t.Fatalf("没有规则的分辨率不该路由：%v", got)
	}
	svc, _ := newStudioTestService(t)
	if _, err := svc.normalizeChannelModelRouteRules(&model.ChannelModel{ID: "entry", Capability: "video"}, []model.ChannelModelRouteRule{
		{Resolutions: []string{"720p"}, Targets: []string{channelRouteSelf}},
		{Resolutions: []string{"720p"}, WithReferenceVideo: true, Targets: []string{channelRouteSelf}},
	}); err != nil {
		t.Fatalf("参考视频规则不应与普通规则算重叠：%v", err)
	}
}
