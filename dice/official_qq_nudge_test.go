//nolint:testpackage // 直接测试未导出的戳一戳解析
package dice

import (
	"testing"

	"github.com/sealdice/botgo/dto"
)

func newNudgeTestAdapter(t *testing.T) *PlatformAdapterOfficialQQ {
	t.Helper()
	pa, _ := newMediaTestAdapter(t, "http://127.0.0.1:1")
	pa.UIN = "102000001"
	pa.EndPoint.UserID = formatDiceIDOfficialQQ(pa.UIN)
	return pa
}

func TestParseOfficialQQNudge(t *testing.T) {
	nested := &dto.WSPayload{RawMessage: []byte(`{"op":0,"t":"GROUP_AT_MESSAGE_CREATE","id":"event-1","d":{"message_type":104,"group_openid":"G1","content":"小华戳了戳你","nudge":{"action":"戳了戳","from":{"id":"M1","member_openid":"M1","username":"小华"},"to":{"id":"BOT","member_openid":"BOT","bot":true,"is_you":true}}}}`)}
	nudge := parseOfficialQQNudge(nested)
	if nudge == nil {
		t.Fatal("应解析出 nudge")
	}
	if nudge.Action != "戳了戳" || nudge.From == nil || nudge.From.MemberOpenID != "M1" {
		t.Fatalf("from 解析错误: %+v", nudge)
	}
	if nudge.To == nil || !nudge.To.IsYou || !nudge.To.Bot {
		t.Fatalf("to 解析错误: %+v", nudge.To)
	}

	// webhook 模式可能是 data 包装
	flat := &dto.WSPayload{RawMessage: []byte(`{"data":{"nudge":{"action":"戳一戳","to":{"is_you":true}}}}`)}
	if got := parseOfficialQQNudge(flat); got == nil || got.Action != "戳一戳" {
		t.Fatalf("data 包装解析失败: %+v", got)
	}

	for name, payload := range map[string]*dto.WSPayload{
		"nil":     nil,
		"empty":   {},
		"garbage": {RawMessage: []byte("not json")},
		"普通消息":    {RawMessage: []byte(`{"d":{"message_type":0,"content":"hi"}}`)},
	} {
		if got := parseOfficialQQNudge(payload); got != nil {
			t.Errorf("%s: 不应解析出 nudge: %+v", name, got)
		}
	}
}

func TestOfficialQQNudgePokeEventGroup(t *testing.T) {
	pa := newNudgeTestAdapter(t)
	groupID := formatDiceIDOfficialQQGroupOpenID(pa.UIN, "G1")
	msg := &Message{MessageType: "group", GroupID: groupID, Sender: SenderBase{UserID: "OpenQQ:102000001-FALLBACK"}}

	// 群成员戳机器人
	nudge := &officialQQNudge{
		Action: "戳了戳",
		From:   &officialQQNudgeUser{ID: "M1", MemberOpenID: "M1", Username: "小华"},
		To:     &officialQQNudgeUser{ID: "BOT", MemberOpenID: "BOT", Bot: true, IsYou: true},
	}
	poke := pa.officialQQNudgePokeEvent(&dto.WSPayload{}, msg, nudge, "G1")
	if poke.IsPrivate {
		t.Fatal("群戳一戳不应标记为私聊")
	}
	if poke.GroupID != groupID {
		t.Fatalf("GroupID = %q", poke.GroupID)
	}
	if want := formatDiceIDOfficialQQMemberOpenID(pa.UIN, "G1", "M1"); poke.SenderID != want {
		t.Fatalf("SenderID = %q, want %q", poke.SenderID, want)
	}
	if poke.TargetID != pa.EndPoint.UserID {
		t.Fatalf("TargetID = %q, want 端点自身 %q", poke.TargetID, pa.EndPoint.UserID)
	}

	// 群成员戳另一个成员：目标不是机器人
	nudge = &officialQQNudge{
		From: &officialQQNudgeUser{MemberOpenID: "M1"},
		To:   &officialQQNudgeUser{MemberOpenID: "M2"},
	}
	poke = pa.officialQQNudgePokeEvent(&dto.WSPayload{}, msg, nudge, "G1")
	if want := formatDiceIDOfficialQQMemberOpenID(pa.UIN, "G1", "M2"); poke.TargetID != want {
		t.Fatalf("TargetID = %q, want %q", poke.TargetID, want)
	}

	// 机器人自己戳人：发送方是端点自身，扩展里会忽略（SenderID != 自己 才回复）
	nudge = &officialQQNudge{
		From: &officialQQNudgeUser{ID: "BOT", IsYou: true},
		To:   &officialQQNudgeUser{MemberOpenID: "M2"},
	}
	poke = pa.officialQQNudgePokeEvent(&dto.WSPayload{}, msg, nudge, "G1")
	if poke.SenderID != pa.EndPoint.UserID {
		t.Fatalf("SenderID = %q, want 端点自身", poke.SenderID)
	}

	// 没有 nudge 字段时退化为消息里的发送者
	poke = pa.officialQQNudgePokeEvent(&dto.WSPayload{}, msg, nil, "G1")
	if poke.SenderID != "OpenQQ:102000001-FALLBACK" || poke.TargetID != "" {
		t.Fatalf("退化结果异常: %+v", poke)
	}
}

func TestOfficialQQNudgePokeEventC2C(t *testing.T) {
	pa := newNudgeTestAdapter(t)
	msg := &Message{MessageType: "private", Sender: SenderBase{UserID: formatDiceIDOfficialQQUserOpenID(pa.UIN, "U1")}}
	nudge := &officialQQNudge{
		From: &officialQQNudgeUser{ID: "U1", Username: "小华"},
		To:   &officialQQNudgeUser{ID: "BOT", IsYou: true},
	}
	poke := pa.officialQQNudgePokeEvent(&dto.WSPayload{}, msg, nudge, "")
	if !poke.IsPrivate {
		t.Fatal("单聊戳一戳应标记为私聊")
	}
	if poke.GroupID != "" {
		t.Fatalf("单聊不应有 GroupID，实际 %q", poke.GroupID)
	}
	if want := formatDiceIDOfficialQQUserOpenID(pa.UIN, "U1"); poke.SenderID != want {
		t.Fatalf("SenderID = %q, want %q", poke.SenderID, want)
	}
	if poke.TargetID != pa.EndPoint.UserID {
		t.Fatalf("TargetID = %q, want 端点自身", poke.TargetID)
	}

	// to 没有 is_you，但 openid 恰好是机器人自己（用 mentions 里的 is_you 兜底）
	payload := &dto.WSPayload{RawMessage: []byte(`{"d":{"mentions":[{"id":"BOT1","is_you":true}]}}`)}
	nudge = &officialQQNudge{
		From: &officialQQNudgeUser{ID: "U1"},
		To:   &officialQQNudgeUser{ID: "BOT1"},
	}
	if got := pa.officialQQNudgePokeEvent(payload, msg, nudge, ""); got.TargetID != pa.EndPoint.UserID {
		t.Fatalf("应识别出被戳的是机器人自己，实际 %q", got.TargetID)
	}
}

func TestChatConsoleNudgeText(t *testing.T) {
	payload := &dto.Message{MessageType: chatConsoleMsgTypeNudge}
	if got := chatConsoleInboundText("小华戳了戳你", payload, nil); got != "[戳一戳] 小华戳了戳你" {
		t.Fatalf("带正文时应加标记，实际 %q", got)
	}
	if got := chatConsoleInboundText("", payload, nil); got != "[戳一戳]" {
		t.Fatalf("无正文时应给出标记，实际 %q", got)
	}
	if got := chatConsoleInboundText("[戳一戳] 已有标记", payload, nil); got != "[戳一戳] 已有标记" {
		t.Fatalf("已带标记时不应重复，实际 %q", got)
	}
}

func TestOfficialQQNudgePassiveID(t *testing.T) {
	// 消息事件优先用 d.id（被动回复的 msg_id）
	msgID, eventID := officialQQNudgePassiveID(&dto.Message{ID: "ROBOT1.0_x"}, &dto.WSPayload{})
	if msgID != "ROBOT1.0_x" || eventID != "" {
		t.Fatalf("msgID=%q eventID=%q", msgID, eventID)
	}
	// 没有 d.id 才退回事件最外层的 id
	msgID, eventID = officialQQNudgePassiveID(&dto.Message{}, &dto.WSPayload{WSPayloadBase: dto.WSPayloadBase{EventID: "EV1"}})
	if msgID != "" || eventID != "EV1" {
		t.Fatalf("msgID=%q eventID=%q", msgID, eventID)
	}
	// 两者都没有时都不设，调用方会退回主动消息
	if msgID, eventID := officialQQNudgePassiveID(nil, nil); msgID != "" || eventID != "" {
		t.Fatalf("msgID=%q eventID=%q", msgID, eventID)
	}
	// 空白 id 不算有效消息 id，仍退回 event_id
	msgID, eventID = officialQQNudgePassiveID(&dto.Message{ID: "   "}, &dto.WSPayload{WSPayloadBase: dto.WSPayloadBase{EventID: "EV2"}})
	if msgID != "" || eventID != "EV2" {
		t.Fatalf("msgID=%q eventID=%q", msgID, eventID)
	}
}
