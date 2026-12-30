package consumer

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"watchAlert/config"
	"watchAlert/internal/cache"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
	"watchAlert/internal/repo"
)

type noSilenceCache struct{ cache.InterEntryCache }

func (noSilenceCache) Silence() cache.SilenceCacheInterface { return noSilences{} }

type noSilences struct{ cache.SilenceCacheInterface }

func (noSilences) GetAlertMutes(string) ([]string, error) { return nil, nil }

// startSMTP 启动一个最小的 SMTP 服务, 每收到一封邮件就把其收件人写入 channel
func startSMTP(t *testing.T) (int, <-chan []string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })

	mails := make(chan []string, 10)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				var rcpt []string
				r := bufio.NewScanner(conn)
				fmt.Fprint(conn, "220 test\r\n")
				for inData := false; r.Scan(); {
					line := r.Text()
					switch {
					case inData && line == ".":
						inData = false
						mails <- rcpt
						fmt.Fprint(conn, "250 ok\r\n")
					case inData:
					case strings.HasPrefix(line, "EHLO"):
						fmt.Fprint(conn, "250-test\r\n250 AUTH PLAIN\r\n")
					case strings.HasPrefix(line, "AUTH"):
						fmt.Fprint(conn, "235 ok\r\n")
					case strings.HasPrefix(line, "RCPT TO:"):
						rcpt = append(rcpt, strings.Trim(strings.TrimPrefix(line, "RCPT TO:"), "<>"))
						fmt.Fprint(conn, "250 ok\r\n")
					case line == "DATA":
						inData = true
						fmt.Fprint(conn, "354 go\r\n")
					default:
						fmt.Fprint(conn, "250 ok\r\n")
					}
				}
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, mails
}

func TestHandleAlertEmailRecipients(t *testing.T) {
	config.Application.Database = config.Database{Type: "sqlite", Path: filepath.Join(t.TempDir(), "test.db")}
	db := repo.NewRepoEntry()
	c := ctx.NewContext(context.Background(), db, noSilenceCache{})

	port, mails := startSMTP(t)
	settings := models.Settings{IsInit: 1}
	settings.CommunicationConfig.Email.ServerAddress = "127.0.0.1"
	settings.CommunicationConfig.Email.Port = port
	settings.CommunicationConfig.Email.Email = "watchalert@example.com"

	dutyId := "duty-1"
	route := models.Route{
		NoticeType:   "Email",
		NoticeTmplId: "tmpl",
		Severitys:    []string{"P0"},
		Subject:      "alert",
		To:           []string{"ops@example.com"},
	}
	for _, row := range []any{
		&settings,
		&models.NoticeTemplateExample{ID: "tmpl", NoticeType: "Email", Template: "{{ .RuleName }}"},
		&models.Member{UserId: "u1", UserName: "alice", Email: "alice@example.com"},
		&models.Member{UserId: "u2", UserName: "bob"},
		&models.DutySchedule{DutyId: dutyId, Time: time.Now().Format("2006-1-2"), Users: []models.DutyUser{{UserId: "u1"}, {UserId: "u2"}}},
		&models.AlertNotice{TenantId: "t1", Uuid: "no-duty", Routes: []models.Route{route}},
		&models.AlertNotice{TenantId: "t1", Uuid: "with-duty", DutyId: &dutyId, Routes: []models.Route{route}},
	} {
		if err := db.DB().Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	for noticeId, want := range map[string][]string{
		"no-duty":   {"ops@example.com"},
		"with-duty": {"ops@example.com", "alice@example.com"},
	} {
		t.Run(noticeId, func(t *testing.T) {
			event := &models.AlertCurEvent{TenantId: "t1", RuleName: "cpu", Severity: "P0", Fingerprint: "f1"}
			if err := handleAlert(c, "upgrade", models.FaultCenter{TenantId: "t1"}, noticeId, []*models.AlertCurEvent{event}); err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-mails:
				if !slices.Equal(got, want) {
					t.Errorf("recipients: got %v, want %v", got, want)
				}
			case <-time.After(time.Second):
				var record models.NoticeRecord
				db.DB().Where("n_obj = ?", noticeId).Last(&record)
				t.Errorf("no mail was sent, notice record: %q", record.ErrMsg)
			}
		})
	}
}
