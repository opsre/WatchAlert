package consumer

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"watchAlert/alert/mute"
	"watchAlert/alert/process"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
	mediums "watchAlert/pkg/medium"
	"watchAlert/pkg/templates"
	"watchAlert/pkg/tools"

	"github.com/zeromicro/go-zero/core/logc"
	"golang.org/x/sync/errgroup"
)

// handleAlert 处理告警逻辑
func handleAlert(ctx *ctx.Context, processType string, faultCenter models.FaultCenter, noticeId string, alerts []*models.AlertCurEvent) error {
	curTime := time.Now().Unix()
	g := new(errgroup.Group)

	// 获取通知对象详细信息
	noticeData, err := getNoticeData(ctx, faultCenter.TenantId, noticeId)
	if err != nil {
		logc.Error(ctx.Ctx, fmt.Sprintf("Failed to get notice data: %v", err))
		return err
	}

	// 按告警等级分组
	severityGroups := make(map[string][]*models.AlertCurEvent)
	for _, alert := range alerts {
		severityGroups[alert.Severity] = append(severityGroups[alert.Severity], alert)
	}

	// 告警聚合
	var aggregationEvents map[string][]*models.AlertCurEvent
	if processType == "alarm" {
		aggregationEvents = alarmAggregation(ctx, processType, faultCenter, severityGroups)
	} else {
		aggregationEvents = severityGroups
	}

	for severity, events := range aggregationEvents {
		g.Go(func() error {
			if events == nil {
				return nil
			}

			// 获取当前事件等级对应的路由配置
			routes := getNoticeRoutes(noticeData, severity)
			for _, event := range events {
				if event.Fingerprint == "" {
					continue
				}

				if mute.IsMuted(mute.MuteParams{
					IsRecovered:   event.IsRecovered,
					TenantId:      event.TenantId,
					Labels:        event.Labels,
					RecoverNotify: faultCenter.RecoverNotify,
				}) {
					continue
				}

				if processType == "alarm" && !event.IsRecovered {
					event.LastSendTime = curTime
					ctx.Redis.Alert().PushAlertEvent(event)
				}

				if len(routes) == 0 {
					logc.Infof(ctx.Ctx, "没有匹配的通知策略, 告警事件名称: %s, 通知对象名称: %s", event.RuleName, noticeData.Name)
				}

				for _, route := range routes {
					// 设置值班用户信息
					event.DutyUser = strings.Join(getDutyUsers(ctx, noticeData, route.NoticeType), " ")

					// 生成告警内容
					content := generateAlertContent(ctx, event, noticeData, route)

					// 收件人 = 路由中配置的收件人 + 值班用户的联系方式
					recipients := slices.Concat(route.To, getDutyContacts(ctx, noticeData, route.NoticeType))

					// 构建邮件信息
					email := models.Email{
						Subject: route.Subject,
						To:      recipients,
						CC:      route.CC,
					}

					phone := models.Phone{
						To: recipients,
					}

					sms := models.SMS{
						To: recipients,
					}

					// 发送告警
					err := mediums.Sender(ctx, mediums.SendParams{
						TenantId:    event.TenantId,
						EventId:     event.EventId,
						RuleName:    event.RuleName,
						Severity:    event.Severity,
						NoticeType:  route.NoticeType,
						NoticeId:    noticeId,
						NoticeName:  noticeData.Name,
						IsRecovered: event.IsRecovered,
						Hook:        route.Hook,
						Headers:     route.Headers,
						Email:       email,
						Phone:       phone,
						SMS:         sms,
						Content:     content,
						Sign:        route.Sign,
					})
					if err != nil {
						logc.Error(ctx.Ctx, fmt.Sprintf("Failed to send alert: %v", err))
					}
				}
			}

			return nil
		})
	}

	return g.Wait()
}

// SendAlertClaimedNotification sends an acknowledgement notification through the
// notice objects selected for the alert by the fault center's routing rules.
func SendAlertClaimedNotification(ctx *ctx.Context, faultCenter models.FaultCenter, event *models.AlertCurEvent, username string) {
	if event == nil {
		return
	}

	noticeIDs := (&AlertGroups{}).getNoticeId(event, faultCenter)
	message := fmt.Sprintf("%s 认领了告警 #%s", username, event.EventId)
	for _, noticeID := range noticeIDs {
		noticeData, err := getNoticeData(ctx, event.TenantId, noticeID)
		if err != nil {
			logc.Errorf(ctx.Ctx, "failed to get notice object for alert acknowledgement, eventID=%s, noticeID=%s, err=%v", event.EventId, noticeID, err)
			continue
		}

		for _, route := range getNoticeRoutes(noticeData, event.Severity) {
			if err := mediums.Sender(ctx, mediums.SendParams{
				TenantId:   event.TenantId,
				EventId:    event.EventId,
				RuleName:   event.RuleName,
				Severity:   event.Severity,
				NoticeType: route.NoticeType,
				NoticeId:   noticeID,
				NoticeName: noticeData.Name,
				Hook:       route.Hook,
				Headers:    route.Headers,
				Content:    acknowledgementContent(route.NoticeType, message, event.EventId, username),
				Sign:       route.Sign,
			}); err != nil {
				logc.Errorf(ctx.Ctx, "failed to send alert acknowledgement, eventID=%s, noticeID=%s, type=%s, err=%v", event.EventId, noticeID, route.NoticeType, err)
			}
		}
	}
}

func acknowledgementContent(noticeType, message, eventID, username string) string {
	var content any
	switch noticeType {
	case "FeiShu":
		content = map[string]any{"msg_type": "text", "content": map[string]string{"text": message}}
	case "DingDing", "WeChat":
		content = map[string]any{"msgtype": "text", "text": map[string]string{"content": message}}
	case "Slack":
		content = map[string]string{"text": message}
	case "WebHook", "SREFlow":
		content = map[string]string{"text": message, "eventId": eventID, "username": username}
	default:
		return message
	}

	encoded, err := json.Marshal(content)
	if err != nil {
		return message
	}
	return string(encoded)
}

// alarmAggregation 告警聚合
func alarmAggregation(ctx *ctx.Context, processType string, faultCenter models.FaultCenter, alertGroups map[string][]*models.AlertCurEvent) map[string][]*models.AlertCurEvent {
	// 仅当 processType 为 "alarm" 时执行聚合
	if processType != "alarm" {
		return alertGroups
	}

	curTime := time.Now().Unix()
	newAlertGroups := alertGroups
	switch faultCenter.GetAlarmAggregationType() {
	case "Rule":
		for severity, events := range alertGroups {
			newAlertGroups[severity] = withRuleGroupByAlerts(ctx, curTime, events)
		}
	case "Label":
		labelKeys := normalizeAggregationLabels(faultCenter.AggregationLabels)
		if len(labelKeys) == 0 {
			return alertGroups
		}
		for severity, events := range alertGroups {
			newAlertGroups[severity] = withLabelGroupByAlerts(ctx, curTime, events, labelKeys)
		}
	default:
		return alertGroups
	}

	return newAlertGroups
}

// withRuleGroupByAlerts 聚合告警
func withRuleGroupByAlerts(ctx *ctx.Context, timeInt int64, alerts []*models.AlertCurEvent) []*models.AlertCurEvent {
	if len(alerts) <= 1 {
		return alerts
	}

	for i := range alerts {
		alert := alerts[i]
		if !alert.IsRecovered {
			alert.LastSendTime = timeInt
			ctx.Redis.Alert().PushAlertEvent(alert)
		}
	}

	event := *alerts[0]
	event.Annotations += fmt.Sprintf("\n聚合 %d 条消息，详情请前往 WatchAlert 查看\n", len(alerts))
	return []*models.AlertCurEvent{&event}
}

func normalizeAggregationLabels(labels []string) []string {
	result := make([]string, 0, len(labels))
	seen := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		if _, exists := seen[label]; exists {
			continue
		}
		seen[label] = struct{}{}
		result = append(result, label)
	}
	return result
}

func withLabelGroupByAlerts(ctx *ctx.Context, timeInt int64, alerts []*models.AlertCurEvent, labelKeys []string) []*models.AlertCurEvent {
	groups := make(map[string][]*models.AlertCurEvent)
	groupOrder := make([]string, 0)

	for index, alert := range alerts {
		values := make([]string, 0, len(labelKeys))
		missingLabel := false
		for _, labelKey := range labelKeys {
			value, ok := alert.Labels[labelKey]
			if !ok || value == nil {
				missingLabel = true
				break
			}
			values = append(values, fmt.Sprint(value))
		}

		// Events missing any configured label remain independent instead of
		// being grouped together under an artificial empty value.
		groupKey := fmt.Sprintf("__missing_%d", index)
		if !missingLabel {
			groupKey = strings.Join(values, "\x00")
		}
		if _, exists := groups[groupKey]; !exists {
			groupOrder = append(groupOrder, groupKey)
		}
		groups[groupKey] = append(groups[groupKey], alert)
	}

	result := make([]*models.AlertCurEvent, 0, len(groupOrder))
	for _, groupKey := range groupOrder {
		group := groups[groupKey]
		if len(group) > 1 {
			result = append(result, withRuleGroupByAlerts(ctx, timeInt, group)...)
		} else {
			result = append(result, group[0])
		}
	}
	return result
}

// getNoticeData 获取 Notice 数据
func getNoticeData(ctx *ctx.Context, tenantId, noticeId string) (models.AlertNotice, error) {
	return ctx.DB.Notice().Get(tenantId, noticeId)
}

// getNoticeRoutes 获取事件等级对应的路由配置
func getNoticeRoutes(notice models.AlertNotice, severity string) []models.Route {
	var routes []models.Route
	if notice.Routes != nil {
		for i, route := range notice.Routes {
			if process.NotInTheEffectiveTime(route.EffectiveTime) {
				logc.Infof(ctx.Ctx, "Notice %v route [%v] is not in effective time", notice.Name, i+1)
				continue
			}
			if slices.Contains(route.Severitys, severity) {
				routes = append(routes, route)
			}
		}
	}

	return routes
}

type WebhookContent struct {
	Alarm     *models.AlertCurEvent `json:"alarm"`
	DutyUsers []models.DutyUser     `json:"dutyUsers"`
}

// generateAlertContent 生成告警内容
func generateAlertContent(ctx *ctx.Context, alert *models.AlertCurEvent, noticeData models.AlertNotice, route models.Route) string {
	if route.NoticeType == "WebHook" || route.NoticeType == "SREFlow" {
		users, ok := ctx.DB.DutyCalendar().GetDutyUserData(*noticeData.GetDutyId(), time.Now().Format("2006-1-2"))
		if !ok || len(users) == 0 {
			logc.Error(ctx.Ctx, "Failed to get duty users, noticeName: ", noticeData.Name)
		}

		var dutyUsers = []models.DutyUser{}
		for _, user := range users {
			dutyUsers = append(dutyUsers, models.DutyUser{
				Email:    user.Email,
				Mobile:   user.Phone,
				UserId:   user.UserId,
				Username: user.UserName,
			})
		}
		content := WebhookContent{
			Alarm:     alert,
			DutyUsers: dutyUsers,
		}

		return tools.JsonMarshalToString(content)
	}

	template, err := templates.NewTemplate(ctx, *alert, route)
	if err != nil {
		logc.Error(ctx.Ctx, fmt.Sprintf("Failed to create template: %v", err))
		return ""
	}
	return template.CardContentMsg
}

// getDutyContacts 获取值班用户的联系方式(邮箱/手机号), 未填写的用户会被跳过
func getDutyContacts(ctx *ctx.Context, noticeData models.AlertNotice, noticeType string) []string {
	if noticeType != "Email" && noticeType != "Phone" && noticeType != "SMS" {
		return nil
	}

	users, _ := ctx.DB.DutyCalendar().GetDutyUserData(*noticeData.GetDutyId(), time.Now().Format("2006-1-2"))
	var contacts []string
	for _, user := range users {
		contact := user.Phone
		if noticeType == "Email" {
			contact = user.Email
		}
		if contact != "" {
			contacts = append(contacts, contact)
		}
	}
	return contacts
}

// getDutyUsers 获取值班用户在通知内容中的展示名称
func getDutyUsers(ctx *ctx.Context, noticeData models.AlertNotice, noticeType string) []string {
	var us []string
	users, ok := ctx.DB.DutyCalendar().GetDutyUserData(*noticeData.GetDutyId(), time.Now().Format("2006-1-2"))
	if ok {
		switch noticeType {
		case "FeiShu":
			for _, user := range users {
				us = append(us, fmt.Sprintf("<at id=%s></at>", user.DutyUserId))
			}
			return us
		case "DingDing":
			for _, user := range users {
				us = append(us, fmt.Sprintf("@%s", user.DutyUserId))
			}
			return us
		case "Email", "WeChat", "WebHook", "SREFlow":
			for _, user := range users {
				us = append(us, fmt.Sprintf("@%s", user.UserName))
			}
			return us
		case "Slack":
			for _, user := range users {
				us = append(us, fmt.Sprintf("<@%s>", user.DutyUserId))
			}
			return us
		case "Phone", "SMS":
			for _, user := range users {
				if user.Phone == "" {
					continue
				}
				us = append(us, user.Phone)
			}
			return us
		}
	}

	return []string{"暂无"}
}
