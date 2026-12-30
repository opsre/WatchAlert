package process

import (
	"testing"
	"time"
	"watchAlert/internal/models"
)

// 跨天的时间段内, 规则和通知路由必须生效
func TestNotInTheEffectiveTimeOvernight(t *testing.T) {
	now := time.Now()
	seconds := now.Hour()*3600 + now.Minute()*60
	// 从现在开始, 到现在的前两分钟结束: 几乎覆盖全天, 且开始时间大于结束时间
	et := models.EffectiveTime{
		Week:      []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"},
		StartTime: seconds,
		EndTime:   seconds - 120,
	}
	if et.EndTime < 0 {
		t.Skip("too close to midnight")
	}
	if NotInTheEffectiveTime(et) {
		t.Errorf("%s is inside of %d - %d", now.Format("15:04"), et.StartTime, et.EndTime)
	}
}
