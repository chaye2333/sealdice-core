package dice

// 官方 QQ「戳一戳」（nudge）。
//
// 开放平台把戳一戳做成消息事件的一个变体：message_type=104，事件体里多一个 nudge 对象
//
//	nudge.from / nudge.to: 戳的人与被戳的人（id / member_openid / username / member_nickname / bot / is_you）
//	nudge.action:         动作文案，默认「戳一戳」
//
// botgo 的 dto.Message 还没有 nudge 字段，所以这里从原始报文里自取，再转成海豹的
// PokeEvent 交给既有扩展（「其它:戳一戳」文案、QQEnablePoke 开关都照旧生效）。

import (
	"encoding/json"
	"strings"

	"github.com/sealdice/botgo/dto"

	"sealdice-core/dice/events"
)

// officialQQMessageTypeNudge 官方消息类型：戳一戳（message_type=104）。
const officialQQMessageTypeNudge = 104

// officialQQNudgeUser 戳一戳事件里的 from / to。
type officialQQNudgeUser struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	MemberOpenID   string `json:"member_openid"`
	MemberNickname string `json:"member_nickname"`
	UnionOpenID    string `json:"union_openid"`
	Bot            bool   `json:"bot"`
	IsYou          bool   `json:"is_you"`
}

// officialQQNudge 戳一戳事件里 nudge 字段的内容。
type officialQQNudge struct {
	Action string               `json:"action"`
	From   *officialQQNudgeUser `json:"from"`
	To     *officialQQNudgeUser `json:"to"`
}

// officialQQNudgeOpenID 取一个能用的 openid：群成员事件里是 member_openid，单聊里是 id。
func officialQQNudgeOpenID(u *officialQQNudgeUser) string {
	if u == nil {
		return ""
	}
	if id := strings.TrimSpace(u.MemberOpenID); id != "" {
		return id
	}
	return strings.TrimSpace(u.ID)
}

// parseOfficialQQNudge 从原始事件体里取出 nudge（botgo 还没建模）。
// webhook 模式的事件体可能是 {"d":{...}} 也可能是 {"data":{...}}，两种都认。
func parseOfficialQQNudge(event *dto.WSPayload) *officialQQNudge {
	if event == nil || len(event.RawMessage) == 0 {
		return nil
	}
	var payload struct {
		D struct {
			Nudge *officialQQNudge `json:"nudge"`
		} `json:"d"`
		Data struct {
			Nudge *officialQQNudge `json:"nudge"`
		} `json:"data"`
	}
	if err := json.Unmarshal(event.RawMessage, &payload); err != nil {
		return nil
	}
	if payload.D.Nudge != nil {
		return payload.D.Nudge
	}
	return payload.Data.Nudge
}

func officialQQNudgeFrom(n *officialQQNudge) *officialQQNudgeUser {
	if n == nil {
		return nil
	}
	return n.From
}

func officialQQNudgeTo(n *officialQQNudge) *officialQQNudgeUser {
	if n == nil {
		return nil
	}
	return n.To
}

// officialQQNudgeTargetsBot 判断被戳的是不是机器人自己。
// 文档里 to.is_you 就是「是否当前机器人自己」；缺这个字段时退化为比对机器人 openid。
func (pa *PlatformAdapterOfficialQQ) officialQQNudgeTargetsBot(event *dto.WSPayload, to *officialQQNudgeUser) bool {
	if to == nil {
		return false
	}
	if to.IsYou {
		return true
	}
	id := officialQQNudgeOpenID(to)
	if id == "" {
		return false
	}
	if self := pa.parseBotSelfOpenID(event); self != "" && self == id {
		return true
	}
	return pa.botID != "" && pa.botID == id
}

// officialQQNudgePokeEvent 把戳一戳翻译成海豹的 PokeEvent（只做 ID 归一，不产生副作用）。
func (pa *PlatformAdapterOfficialQQ) officialQQNudgePokeEvent(
	event *dto.WSPayload, msg *Message, nudge *officialQQNudge, groupOpenID string,
) *events.PokeEvent {
	isGroup := msg != nil && msg.MessageType == "group"
	from := officialQQNudgeOpenID(officialQQNudgeFrom(nudge))
	to := officialQQNudgeOpenID(officialQQNudgeTo(nudge))

	sender := ""
	switch {
	case nudge != nil && nudge.From != nil && nudge.From.IsYou:
		// 机器人自己戳了别人
		sender = pa.EndPoint.UserID
	case isGroup && from != "":
		sender = formatDiceIDOfficialQQMemberOpenID(pa.UIN, groupOpenID, from)
	case !isGroup && from != "":
		sender = formatDiceIDOfficialQQUserOpenID(pa.UIN, from)
	case msg != nil:
		sender = msg.Sender.UserID
	}

	target := ""
	switch {
	case pa.officialQQNudgeTargetsBot(event, officialQQNudgeTo(nudge)):
		target = pa.EndPoint.UserID
	case to != "" && isGroup:
		target = formatDiceIDOfficialQQMemberOpenID(pa.UIN, groupOpenID, to)
	case to != "":
		target = formatDiceIDOfficialQQUserOpenID(pa.UIN, to)
	}

	poke := &events.PokeEvent{
		SenderID:  sender,
		TargetID:  target,
		IsPrivate: !isGroup,
	}
	if isGroup && msg != nil {
		poke.GroupID = msg.GroupID
	}
	return poke
}

// officialQQNudgeReceive 处理 message_type=104 的「戳一戳」消息。
// 返回 true 表示这条消息已经当作戳一戳处理完，调用方不要再执行指令 / 记录普通消息。
func (pa *PlatformAdapterOfficialQQ) officialQQNudgeReceive(
	event *dto.WSPayload, msg *Message, payload *dto.Message,
	kind, targetOpenID, senderOpenID string, full bool,
) bool {
	if payload == nil || payload.MessageType != officialQQMessageTypeNudge {
		return false
	}
	nudge := parseOfficialQQNudge(event)
	groupOpenID := ""
	if msg != nil && msg.MessageType == "group" {
		if _, openID, ok := ParseOfficialQQGroupID(msg.GroupID); ok {
			groupOpenID = openID
		}
	}
	poke := pa.officialQQNudgePokeEvent(event, msg, nudge, groupOpenID)

	// 控制台里也留一条。平台给的 content 就是动作文案（例如「小华戳了戳你」），
	// 万一没有 content 就用 action 兜底。
	if msg != nil && strings.TrimSpace(msg.Message) == "" {
		action := "戳一戳"
		if nudge != nil && strings.TrimSpace(nudge.Action) != "" {
			action = strings.TrimSpace(nudge.Action)
		}
		msg.Message = action
	}
	pa.recordChatConsoleInbound(msg, payload, kind, targetOpenID, senderOpenID, full, event)

	if pa.EndPoint == nil || pa.EndPoint.Session == nil {
		return true
	}
	pa.EndPoint.Session.OnPoke(CreateTempCtx(pa.EndPoint, msg), poke)
	return true
}
