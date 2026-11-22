//nolint:testpackage // 直接测试未导出的按键标记解析
package dice

import (
	"strings"
	"testing"

	"github.com/sealdice/botgo/dto/keyboard"
)

func TestParseOfficialQQButtons(t *testing.T) {
	text := "{$t玩家} 的「侦查」检定结果为 (1)=1/50 成功\n" +
		"[按键:重投=.r 侦查|暗骰=.ra 侦查]\n" +
		"[按键:查看帮助=.help|规则=.help coc]"

	got := parseOfficialQQButtons(text)
	if len(got.Issues) != 0 {
		t.Fatalf("不应有警告: %v", got.Issues)
	}
	// 标记行整行摘除，正文只剩第一行，且不留空行
	if got.Text != "{$t玩家} 的「侦查」检定结果为 (1)=1/50 成功" {
		t.Fatalf("正文 = %q", got.Text)
	}
	if len(got.Rows) != 2 {
		t.Fatalf("应有 2 行按钮，实际 %d", len(got.Rows))
	}
	if len(got.Rows[0]) != 2 || got.Rows[0][0].Label != "重投" || got.Rows[0][0].Data != ".r 侦查" {
		t.Fatalf("第 1 行 = %+v", got.Rows[0])
	}
	if got.Rows[0][1].Label != "暗骰" || got.Rows[0][1].Data != ".ra 侦查" {
		t.Fatalf("第 1 行第 2 个 = %+v", got.Rows[0][1])
	}
	if got.Rows[1][1].Label != "规则" || got.Rows[1][1].Data != ".help coc" {
		t.Fatalf("第 2 行 = %+v", got.Rows[1])
	}
}

func TestParseOfficialQQButtonsInline(t *testing.T) {
	// 标记和文字在同一行：摘掉标记，保留文字
	got := parseOfficialQQButtons("结果: 成功 [按键:重投=.r] 祝好运")
	if got.Text != "结果: 成功  祝好运" {
		t.Fatalf("正文 = %q", got.Text)
	}
	if len(got.Rows) != 1 || got.Rows[0][0].Data != ".r" {
		t.Fatalf("rows = %+v", got.Rows)
	}

	// 一行里两个标记 = 两行按钮
	got = parseOfficialQQButtons("[按键:a=.a][按键:b=.b]")
	if len(got.Rows) != 2 {
		t.Fatalf("一行两个标记应得到 2 行，实际 %d", len(got.Rows))
	}
	if got.Text != "" {
		t.Fatalf("整行都是标记时应清空，实际 %q", got.Text)
	}
}

func TestParseOfficialQQButtonsInvalid(t *testing.T) {
	cases := map[string]string{
		"缺等号":  "[按键:重投]",
		"文字为空": "[按键:=.r]",
		"指令为空": "[按键:重投=]",
	}
	for name, input := range cases {
		got := parseOfficialQQButtons(input)
		if len(got.Rows) != 0 {
			t.Errorf("%s: 不应解析出按钮 %+v", name, got.Rows)
		}
		if len(got.Issues) == 0 {
			t.Errorf("%s: 应记录一条警告", name)
		}
		// 解析失败时原样保留，方便骰主发现写错了
		if !strings.Contains(got.Text, "[按键:") {
			t.Errorf("%s: 应原样保留标记，实际 %q", name, got.Text)
		}
	}

	// 没有闭合方括号：按普通文本处理，不吞掉后面的内容
	got := parseOfficialQQButtons("正文\n[按键:重投=.r")
	if len(got.Rows) != 0 || !strings.Contains(got.Text, "[按键:重投=.r") {
		t.Fatalf("未闭合标记处理错误: %+v", got)
	}

	// 不含标记的文本原样返回
	if got := parseOfficialQQButtons("普通正文\n[图:data/a.png]"); got.Text != "普通正文\n[图:data/a.png]" || len(got.Rows) != 0 {
		t.Fatalf("普通文本被改动: %+v", got)
	}
}

func TestParseOfficialQQButtonsLimits(t *testing.T) {
	var sb strings.Builder
	for i := range officialQQButtonMaxRows + 2 {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("[按键:")
		for j := range officialQQButtonMaxPerRow + 2 {
			if j > 0 {
				sb.WriteString("|")
			}
			sb.WriteString("a=")
			sb.WriteString(".x")
		}
		sb.WriteString("]")
	}
	got := parseOfficialQQButtons(sb.String())
	if len(got.Rows) != officialQQButtonMaxRows {
		t.Fatalf("行数 = %d，应截断到 %d", len(got.Rows), officialQQButtonMaxRows)
	}
	for i, row := range got.Rows {
		if len(row) != officialQQButtonMaxPerRow {
			t.Fatalf("第 %d 行按钮数 = %d，应截断到 %d", i+1, len(row), officialQQButtonMaxPerRow)
		}
	}
	if len(got.Issues) < 2 {
		t.Fatalf("应记录超限警告，实际 %v", got.Issues)
	}

	// 按钮文字按"汉字算 2 字符"截断到 10
	got = parseOfficialQQButtons("[按键:这是一个很长的按钮名字=.r]")
	if len(got.Rows) != 1 {
		t.Fatalf("rows = %+v", got.Rows)
	}
	label := got.Rows[0][0].Label
	if w := officialQQButtonLabelWidth(label); w > officialQQButtonMaxLabelWide {
		t.Fatalf("截断后宽度 = %d，标签 %q", w, label)
	}
	if label == "" {
		t.Fatal("截断后不该为空")
	}
	// 纯 ASCII 不受影响
	if got := parseOfficialQQButtons("[按键:reroll=.r]"); got.Rows[0][0].Label != "reroll" {
		t.Fatalf("ASCII 标签被改动: %q", got.Rows[0][0].Label)
	}
}

func TestOfficialQQButtonLabelWidth(t *testing.T) {
	cases := map[string]int{
		"":    0,
		"abc": 3,
		"重投":  4,
		"规则a": 5,
		"a重":  3,
	}
	for label, want := range cases {
		if got := officialQQButtonLabelWidth(label); got != want {
			t.Errorf("officialQQButtonLabelWidth(%q) = %d, want %d", label, got, want)
		}
	}
}

func TestBuildOfficialQQButtonKeyboard(t *testing.T) {
	rows := [][]officialQQButtonSpec{
		{{Label: "重投", Data: ".r 侦查"}, {Label: "暗骰", Data: ".ra 侦查"}},
	}
	kb := buildOfficialQQButtonKeyboard(rows, false)
	if kb == nil || kb.Content == nil || len(kb.Content.Rows) != 1 {
		t.Fatalf("键盘结构异常: %+v", kb)
	}
	buttons := kb.Content.Rows[0].Buttons
	if len(buttons) != 2 {
		t.Fatalf("按钮数 = %d", len(buttons))
	}
	first := buttons[0]
	if first.ID == "" || first.ID == buttons[1].ID {
		t.Fatalf("按钮 ID 必须唯一且非空: %q / %q", first.ID, buttons[1].ID)
	}
	if first.RenderData.Label != "重投" || first.RenderData.VisitedLabel != "重投" {
		t.Fatalf("render_data = %+v", first.RenderData)
	}
	if first.Action.Type != keyboard.ActionTypeAtBot {
		t.Fatalf("action.type = %d，应为指令按钮", first.Action.Type)
	}
	if first.Action.Data != ".r 侦查" {
		t.Fatalf("action.data = %q", first.Action.Data)
	}
	if first.Action.Enter {
		t.Fatal("群聊场景不应开启 enter")
	}
	if first.Action.Permission == nil || first.Action.Permission.Type != keyboard.PermissionTypAll {
		t.Fatalf("permission = %+v", first.Action.Permission)
	}

	// 单聊：enter=true，点一下直接发送
	if kb := buildOfficialQQButtonKeyboard(rows, true); !kb.Content.Rows[0].Buttons[0].Action.Enter {
		t.Fatal("单聊场景应开启 enter")
	}

	if kb := buildOfficialQQButtonKeyboard(nil, false); kb != nil {
		t.Fatal("没有按钮时应返回 nil")
	}
}

func TestMergeOfficialQQKeyboards(t *testing.T) {
	user := buildOfficialQQButtonKeyboard([][]officialQQButtonSpec{
		{{Label: "重投", Data: ".r"}, {Label: "暗骰", Data: ".ra"}},
	}, false)
	pa, _ := newMediaTestAdapter(t, "http://127.0.0.1:1")
	pagination := pa.buildPaginationKeyboard("cache", 0, 3)

	if got := mergeOfficialQQKeyboards(nil, pagination); got != pagination {
		t.Fatal("没有文案按钮时应原样返回翻页键盘")
	}
	if got := mergeOfficialQQKeyboards(user, nil); got != user {
		t.Fatal("没有翻页时应原样返回文案按钮")
	}

	merged := mergeOfficialQQKeyboards(user, pagination)
	if merged == nil || len(merged.Content.Rows) != 2 {
		t.Fatalf("合并结果异常: %+v", merged)
	}
	// 文案的按钮在前，翻页在后
	if merged.Content.Rows[0].Buttons[0].Action.Data != ".r" {
		t.Fatalf("第一行应是文案按钮: %+v", merged.Content.Rows[0].Buttons[0])
	}
	if !strings.Contains(merged.Content.Rows[1].Buttons[0].Action.Data, "pg:") {
		t.Fatalf("最后一行应是翻页按钮: %+v", merged.Content.Rows[1].Buttons[0])
	}

	// 文案自己就占满 5 行时，翻页行被丢掉
	full := make([][]officialQQButtonSpec, 0, officialQQButtonMaxRows)
	for range officialQQButtonMaxRows {
		full = append(full, []officialQQButtonSpec{{Label: "x", Data: ".x"}})
	}
	merged = mergeOfficialQQKeyboards(buildOfficialQQButtonKeyboard(full, false), pagination)
	if len(merged.Content.Rows) != officialQQButtonMaxRows {
		t.Fatalf("合并后行数 = %d，应仍为 %d", len(merged.Content.Rows), officialQQButtonMaxRows)
	}
	for _, row := range merged.Content.Rows {
		if strings.Contains(row.Buttons[0].Action.Data, "pg:") {
			t.Fatal("行数已满时应优先丢弃翻页按钮")
		}
	}
}

func TestStripOfficialQQButtons(t *testing.T) {
	if got := stripOfficialQQButtons("a\n[按键:x=.x]\nb"); got != "a\nb" {
		t.Fatalf("剥离结果 = %q", got)
	}
	// 其它方括号语法（海豹码 / CQ 码）不受影响
	for _, keep := range []string{"[图:data/a.png]", "[CQ:image,file=x]", "[文本:hello]"} {
		if got := stripOfficialQQButtons(keep); got != keep {
			t.Errorf("%q 被改动为 %q", keep, got)
		}
	}
}

func TestTakeOfficialQQButtons(t *testing.T) {
	pa, d := newMediaTestAdapter(t, "http://127.0.0.1:1")

	// 开关关掉：剥掉标记，不出键盘
	text, kb := pa.takeOfficialQQButtons("正文\n[按键:重投=.r]", false)
	if kb != nil {
		t.Fatal("关闭开关时不应生成键盘")
	}
	if text != "正文" {
		t.Fatalf("关闭开关时应剥掉标记，实际 %q", text)
	}

	// 开关打开但没开 markdown：仍不发按钮（平台只在 markdown 上渲染）
	d.Config.OfficialQQButtonEnable = true
	text, kb = pa.takeOfficialQQButtons("正文\n[按键:重投=.r]", false)
	if kb != nil {
		t.Fatal("未开启 markdown 时不应生成键盘")
	}
	if text != "正文" {
		t.Fatalf("未开启 markdown 时应剥掉标记，实际 %q", text)
	}

	// 都打开：出键盘，正文干净
	d.Config.OfficialQQUseMarkdown = true
	text, kb = pa.takeOfficialQQButtons("正文\n[按键:重投=.r 侦查|暗骰=.ra 侦查]", false)
	if kb == nil || len(kb.Content.Rows) != 1 || len(kb.Content.Rows[0].Buttons) != 2 {
		t.Fatalf("应生成 1 行 2 个按钮: %+v", kb)
	}
	if text != "正文" {
		t.Fatalf("正文 = %q", text)
	}

	// 没有标记时完全不动
	if got, kb := pa.takeOfficialQQButtons("普通正文", false); got != "普通正文" || kb != nil {
		t.Fatalf("普通文本被改动: %q %+v", got, kb)
	}
}
