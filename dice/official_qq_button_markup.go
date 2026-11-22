package dice

// 官方 QQ 消息按钮：让骰主在自定义文案里直接写按钮。
//
// 语法（一行一个标记，一个标记 = 一行按钮）：
//
//	{$t玩家} 的「侦查」检定结果为 (1)=1/50 成功
//	[按键:重投=.r 侦查|暗骰=.ra 侦查]
//	[按键:查看帮助=.help|规则=.help coc]
//
// 约定：
//   - 标记独占一行时整行摘除，不会留下空行；
//   - | 分隔同一行的按钮，第一个 = 分隔「按钮文字」与「点击后发送的指令」；
//   - 点击等于自动发「@机器人 <指令>」（平台 type=2 指令按钮），所以指令里不要带 @；
//   - 官方限制：一条消息最多 5 行、每行最多 5 个、按钮文字最多 10 字符（汉字算 2）。
//
// 只有 QQ 官方机器人能渲染按钮：其它平台（OneBot 等）在发送层会把标记剥掉。

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sealdice/botgo/dto/keyboard"
)

// 官方限制。
const (
	officialQQButtonMarkupPrefix = "[按键:"
	officialQQButtonMarkupSuffix = "]"
	officialQQButtonMaxRows      = 5
	officialQQButtonMaxPerRow    = 5
	officialQQButtonMaxLabelWide = 10 // 一个汉字算 2 字符
	officialQQButtonDefaultStyle = 1  // 蓝色线框
)

// officialQQButtonSpec 是解析出来的单个按钮。
type officialQQButtonSpec struct {
	Label string
	Data  string
}

// officialQQButtonParseResult 是一次解析的产物。
type officialQQButtonParseResult struct {
	// Text 是摘掉按钮标记后的正文。
	Text string
	// Rows 是按行分组的按钮（已按官方上限截断）。
	Rows [][]officialQQButtonSpec
	// Issues 是需要记日志的警告（格式错误、超限截断）。
	Issues []string
}

// officialQQButtonLabelWidth 按官方口径计算按钮文字宽度：非 ASCII 记 2。
func officialQQButtonLabelWidth(s string) int {
	width := 0
	for _, r := range s {
		if r > 0x7F {
			width += 2
		} else {
			width++
		}
	}
	return width
}

// truncateOfficialQQButtonLabel 把超长按钮文字截断到官方上限（按 rune 截，不会切坏字符）。
func truncateOfficialQQButtonLabel(s string, maxWidth int) string {
	if officialQQButtonLabelWidth(s) <= maxWidth {
		return s
	}
	var b strings.Builder
	width := 0
	for _, r := range s {
		cost := 1
		if r > 0x7F {
			cost = 2
		}
		if width+cost > maxWidth {
			break
		}
		b.WriteRune(r)
		width += cost
	}
	return b.String()
}

// parseOfficialQQButtonRow 解析一行按钮（"文字=指令|文字=指令"）。
func parseOfficialQQButtonRow(body string) ([]officialQQButtonSpec, error) {
	items := strings.Split(body, "|")
	specs := make([]officialQQButtonSpec, 0, len(items))
	for _, item := range items {
		label, data, ok := strings.Cut(item, "=")
		label = strings.TrimSpace(label)
		data = strings.TrimSpace(data)
		if !ok || label == "" || data == "" {
			return nil, fmt.Errorf("按钮应写成「文字=指令」，实际为 %q", strings.TrimSpace(item))
		}
		specs = append(specs, officialQQButtonSpec{Label: label, Data: data})
	}
	if len(specs) == 0 {
		return nil, errors.New("没有按钮")
	}
	return specs, nil
}

// scanOfficialQQButtons 从一行文本里摘出所有标记，返回剩余文本与解析出的按钮行。
// 解析失败的标记原样保留，让骰主在消息里直接看到自己写错了。
func scanOfficialQQButtons(line string, issues *[]string) (string, [][]officialQQButtonSpec) {
	if !strings.Contains(line, officialQQButtonMarkupPrefix) {
		return line, nil
	}
	var (
		out  strings.Builder
		rows [][]officialQQButtonSpec
	)
	rest := line
	for {
		idx := strings.Index(rest, officialQQButtonMarkupPrefix)
		if idx < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:idx])
		tail := rest[idx+len(officialQQButtonMarkupPrefix):]
		end := strings.Index(tail, officialQQButtonMarkupSuffix)
		if end < 0 {
			// 没有闭合，按普通文本处理
			out.WriteString(rest[idx:])
			break
		}
		raw := rest[idx : idx+len(officialQQButtonMarkupPrefix)+end+1]
		specs, err := parseOfficialQQButtonRow(tail[:end])
		if err != nil {
			*issues = append(*issues, err.Error()+"："+raw)
			out.WriteString(raw)
		} else {
			rows = append(rows, specs)
		}
		rest = tail[end+1:]
	}
	return out.String(), rows
}

// parseOfficialQQButtons 解析整段文本：摘掉所有 [按键:...] 标记，返回正文与按钮行。
func parseOfficialQQButtons(text string) officialQQButtonParseResult {
	if !strings.Contains(text, officialQQButtonMarkupPrefix) {
		return officialQQButtonParseResult{Text: text}
	}

	var (
		result = officialQQButtonParseResult{}
		kept   = make([]string, 0, 8)
	)
	for _, line := range strings.Split(text, "\n") {
		clean, rows := scanOfficialQQButtons(line, &result.Issues)
		if len(rows) > 0 {
			result.Rows = append(result.Rows, rows...)
			if strings.TrimSpace(clean) == "" {
				// 整行只有标记：整行摘掉，不留空行
				continue
			}
		}
		kept = append(kept, clean)
	}
	result.Text = strings.TrimRight(strings.Join(kept, "\n"), " \t\r\n")

	// 按官方上限截断
	if len(result.Rows) > officialQQButtonMaxRows {
		result.Issues = append(result.Issues,
			fmt.Sprintf("按钮超过 %d 行，多出的 %d 行已忽略", officialQQButtonMaxRows, len(result.Rows)-officialQQButtonMaxRows))
		result.Rows = result.Rows[:officialQQButtonMaxRows]
	}
	for i, row := range result.Rows {
		if len(row) > officialQQButtonMaxPerRow {
			result.Issues = append(result.Issues,
				fmt.Sprintf("第 %d 行按钮超过 %d 个，多出的已忽略", i+1, officialQQButtonMaxPerRow))
			row = row[:officialQQButtonMaxPerRow]
		}
		for j := range row {
			if officialQQButtonLabelWidth(row[j].Label) > officialQQButtonMaxLabelWide {
				label := truncateOfficialQQButtonLabel(row[j].Label, officialQQButtonMaxLabelWide)
				result.Issues = append(result.Issues,
					fmt.Sprintf("按钮文字 %q 超过 %d 字符，已截断为 %q", row[j].Label, officialQQButtonMaxLabelWide, label))
				row[j].Label = label
			}
		}
		result.Rows[i] = row
	}
	return result
}

// stripOfficialQQButtons 只摘标记、不要按钮（给没有按钮能力的平台用）。
func stripOfficialQQButtons(text string) string {
	return parseOfficialQQButtons(text).Text
}

// buildOfficialQQButtonKeyboard 把按钮行装成平台的 keyboard 对象。
// enter 只有单聊能开（点击后直接发送），群聊/频道必须由用户自己按发送。
func buildOfficialQQButtonKeyboard(rows [][]officialQQButtonSpec, enter bool) *keyboard.MessageKeyboard {
	if len(rows) == 0 {
		return nil
	}
	kbRows := make([]*keyboard.Row, 0, len(rows))
	for i, row := range rows {
		buttons := make([]*keyboard.Button, 0, len(row))
		for j, spec := range row {
			buttons = append(buttons, &keyboard.Button{
				ID: fmt.Sprintf("dice-%d-%d", i, j),
				RenderData: &keyboard.RenderData{
					Label:        spec.Label,
					VisitedLabel: spec.Label,
					Style:        officialQQButtonDefaultStyle,
				},
				Action: &keyboard.Action{
					Type: keyboard.ActionTypeAtBot, // 指令按钮：自动在输入框插入 @机器人 <data>
					Data: spec.Data,
					// 单聊里点一下直接发送；群里平台不支持，交给用户按发送
					Enter: enter,
					Permission: &keyboard.Permission{
						Type: keyboard.PermissionTypAll,
					},
				},
			})
		}
		kbRows = append(kbRows, &keyboard.Row{Buttons: buttons})
	}
	return &keyboard.MessageKeyboard{
		Content: &keyboard.CustomKeyboard{Rows: kbRows},
	}
}

// mergeOfficialQQKeyboards 合并「文案里的按钮」与「翻页按钮」：
// 文案的按钮行在前，翻页行在后；超出 5 行时优先丢翻页。
func mergeOfficialQQKeyboards(user, pagination *keyboard.MessageKeyboard) *keyboard.MessageKeyboard {
	if user == nil {
		return pagination
	}
	if pagination == nil {
		return user
	}
	rows := make([]*keyboard.Row, 0, officialQQButtonMaxRows)
	rows = append(rows, user.Content.Rows...)
	rows = append(rows, pagination.Content.Rows...)
	if len(rows) > officialQQButtonMaxRows {
		rows = rows[:officialQQButtonMaxRows]
	}
	return &keyboard.MessageKeyboard{
		Content: &keyboard.CustomKeyboard{Rows: rows},
	}
}

// takeOfficialQQButtons 从待发文本里摘出按钮标记，返回干净的正文与 keyboard。
//
// 这里是"文案里的按钮"唯一的入口：只要文本经过官 bot 的发送函数（指令回复、
// 入群致辞、通知、.send、扩展直发）都会走到，所以按钮在这些场景都能用。
// 非官方平台由 dice 层的发送函数把标记剥掉（见 stripOfficialQQButtons）。
func (pa *PlatformAdapterOfficialQQ) takeOfficialQQButtons(text string, enter bool) (string, *keyboard.MessageKeyboard) {
	if !strings.Contains(text, officialQQButtonMarkupPrefix) {
		return text, nil
	}
	cfg := &pa.EndPoint.Session.Parent.Config

	if !cfg.OfficialQQButtonEnable {
		// 开关关掉就当普通文本：标记整体摘掉，别让它显示成方括号
		return stripOfficialQQButtons(text), nil
	}

	parsed := parseOfficialQQButtons(text)
	for _, issue := range parsed.Issues {
		pa.officialQQWarnf("official qq 按键标记：%s", issue)
	}
	if len(parsed.Rows) == 0 {
		return parsed.Text, nil
	}
	if !cfg.OfficialQQUseMarkdown {
		// 官方只在 Markdown 消息上渲染按钮；非 markdown 模式发键盘没有意义
		pa.officialQQWarnf("official qq 检测到按键标记，但未开启 officialQQUseMarkdown，已按纯文本发送（不带按钮）")
		return parsed.Text, nil
	}
	return parsed.Text, buildOfficialQQButtonKeyboard(parsed.Rows, enter)
}

// officialQQWarnf 记一条警告；logger 缺失（测试或异常路径）时不 panic。
// 发送链路是热路径，宁可少一条日志也不能把消息带崩。
func (pa *PlatformAdapterOfficialQQ) officialQQWarnf(format string, args ...any) {
	if pa == nil || pa.EndPoint == nil || pa.EndPoint.Session == nil || pa.EndPoint.Session.Parent == nil {
		return
	}
	if logger := pa.EndPoint.Session.Parent.Logger; logger != nil {
		logger.Warnf(format, args...)
	}
}
