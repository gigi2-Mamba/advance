package main

import (
	"reflect"
	"testing"

	"rag-agent/internal/session"
)

func TestExtractPlanPayload(t *testing.T) {
	planJSON := `{"goal":"为版本20001配置JP区域并追加日语","plan":[{"id":1,"action":"查询JP支持的语言","desc":"前置校验","status":"pending"},{"id":2,"action":"新增区域配置","desc":"","status":"pending"}],"current_idx":0}`
	wantPlan := []session.PlanStep{
		{ID: 1, Action: "查询JP支持的语言", Desc: "前置校验", Status: session.StepPending},
		{ID: 2, Action: "新增区域配置", Desc: "", Status: session.StepPending},
	}

	tests := []struct {
		name    string
		content string
		want    *planPayload
	}{
		{
			name:    "意图JSON与planJSON按协议紧邻输出（换行分隔）",
			content: `{"intent":"new_lang","confidence":0.9,"missing":[]}` + "\n" + planJSON,
			want: &planPayload{
				Goal:       "为版本20001配置JP区域并追加日语",
				Plan:       wantPlan,
				CurrentIdx: 0,
			},
		},
		{
			name:    "意图JSON与planJSON之间无空白直接拼接",
			content: `{"intent":"new_lang"}` + planJSON,
			want: &planPayload{
				Goal:       "为版本20001配置JP区域并追加日语",
				Plan:       wantPlan,
				CurrentIdx: 0,
			},
		},
		{
			name:    "纯答疑无JSON（knowledge_qa 不输出任何 JSON）",
			content: "您可以按以下流程新增语言：1. 先通过 query_region_lang_support 查询区域支持的语言…",
			want:    nil,
		},
		{
			name:    "只有意图JSON没有planJSON",
			content: `{"intent":"new_lang","confidence":0.9,"missing":["app_id"]}`,
			want:    nil,
		},
		{
			name:    "意图JSON后紧跟正文文本再planJSON（违规，正文花括号不再被扫到）",
			content: `{"intent":"new_lang"}` + "\n好的，我来说明{规则}。" + "\n" + planJSON,
			want:    nil,
		},
		{
			name:    "纯文本无任何JSON",
			content: "好的，我来说明新增语言的流程。",
			want:    nil,
		},
		{
			name:    "回复以planJSON开头（顺序违规，第一个对象不是意图识别JSON）",
			content: planJSON + "\n" + `{"intent":"new_lang","confidence":0.9}`,
			want:    nil,
		},
		{
			name:    "意图识别JSON缺少intent字段",
			content: `{"confidence":0.9,"missing":[]}` + "\n" + planJSON,
			want:    nil,
		},
		{
			name:    "plan缺少goal或plan字段",
			content: `{"intent":"new_lang"}` + "\n" + `{"current_idx":0}`,
			want:    nil,
		},
		{
			name:    "意图JSON含嵌套对象（slots），配对不串位",
			content: `{"intent":"new_lang","slots":{"app_id":"10001","lang":{"code":"ja","name":"日语"}},"missing":[]}` + "\n" + planJSON,
			want: &planPayload{
				Goal:       "为版本20001配置JP区域并追加日语",
				Plan:       wantPlan,
				CurrentIdx: 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := extractPlanPayload(tt.content)
			if tt.want == nil {
				if ok {
					t.Errorf("extractPlanPayload() = %#v, want not ok", got)
				}
				return
			}
			if !ok {
				t.Fatalf("extractPlanPayload() ok=false, want %#v", *tt.want)
			}
			if !reflect.DeepEqual(got, *tt.want) {
				t.Errorf("extractPlanPayload() = %#v, want %#v", got, *tt.want)
			}
		})
	}
}
